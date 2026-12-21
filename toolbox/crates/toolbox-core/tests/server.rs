use chrono::Utc;
use std::{collections::HashSet, path::Path, sync::Arc, time::Duration};
use tempfile::tempdir;
use tokio::{sync::mpsc, time::timeout};
use toolbox_core::{
    api::Api,
    auth_store::{AuthStore, InMemorySecretBackend},
    delivery::Delivery,
    local::Storage,
    models::ExportFormat,
    project::Draft,
    run::{CopyPage, EditMode, Run, Status},
};

async fn wait_for(api: &Arc<Api>, initial: &Run, target: Status) -> Run {
    let (tx, mut rx) = mpsc::channel(4);
    let (project, id) = (initial.project_id.clone(), initial.id.clone());
    let watcher = api.clone();
    let handle = tokio::spawn(async move { watcher.watch_run(&project, &id, tx).await });
    let result = timeout(Duration::from_secs(30), async {
        while let Some(run) = rx.recv().await {
            if run.status == target {
                return run;
            }
            assert!(run.status.active(), "unexpected status {:?} ({})", run.status, run.error_code);
        }
        panic!("event stream ended before {target:?}");
    })
    .await
    .expect("No authoritative status");
    drop(rx);
    handle.abort();
    result
}

#[tokio::test]
#[ignore = "Run through TestNativeDesktopContract with PostgreSQL and RustFS"]
async fn desktop_to_go() {
    let origin = std::env::var("TOOLBOX_TEST_ORIGIN").unwrap();
    assert!(origin.starts_with("http://127.0.0.1:"));
    let tmp = tempdir().unwrap();
    let store = Storage::open(tmp.path(), &tmp.path().join("cache")).unwrap();
    let auth =
        Arc::new(AuthStore::with_backend(store.db.clone(), Arc::new(InMemorySecretBackend::default())));
    let api = Arc::new(Api::new(&origin, "windows-x86_64", auth).unwrap());
    let user = api.login("13800000000", "fixture", None).await.unwrap().id;
    let input = tmp.path().join("水杯.png");
    image::DynamicImage::new_rgb8(300, 400).save(&input).unwrap();
    let mut draft = Draft { hero_count: 1, detail_count: 0, advanced_mode: true, ..Default::default() };
    draft.product.title = "水杯".into();
    draft.product.sale_quantity = "1 шт".into();
    assert!(draft.import(vec![input]).is_empty());
    let prepared =
        api.prepare(&mut draft, |_| Ok(())).await.expect("project, PUT, confirmation and metadata");
    assert_eq!(draft.project_id.as_deref(), Some(prepared.id.as_str()));
    assert!(draft.sources[0].uploaded());
    assert!(api.projects(1).await.unwrap().items.iter().any(|p| p.id == prepared.id));
    let key = uuid::Uuid::new_v4().to_string();
    let initial = api.start_run(&prepared.id, &key).await.expect("reserve and submit");
    let waiting = wait_for(&api, &initial, Status::WaitingPrompts).await;
    assert_eq!(api.lookup(&key).await.unwrap().unwrap().id, initial.id);
    assert!(api.active_runs().await.unwrap().iter().any(|r| r.run_id == initial.id));
    let mut page = CopyPage::from(&waiting.sections[0]);
    page.editable_copy = "Бутылка 1 шт.".into();
    let confirmed = api.confirm(&initial.id, &[page]).await.unwrap();
    assert_eq!(initial.id, confirmed.id);
    let completed = wait_for(&api, &initial, Status::Completed).await;
    assert_eq!(completed.ready(), 1);
    let first = api.project(&prepared.id).await.unwrap();
    let section = first.ordered()[0];
    let original = section.active().unwrap().id.clone();
    let edit_key = uuid::Uuid::new_v4().to_string();
    let edit = api.refine(&section.id, EditMode::Repaint, "改成浅蓝背景", &edit_key).await.unwrap();
    assert_eq!(edit.target_section_id.as_deref(), Some(section.id.as_str()));
    let _ = wait_for(&api, &edit, Status::Completed).await;
    let edited = api.project(&first.id).await.unwrap();
    assert_ne!(edited.ordered()[0].active().unwrap().id, original);
    api.activate(&section.id, &original).await.unwrap();
    let active = api.project(&first.id).await.unwrap();
    assert_eq!(active.ordered()[0].active().unwrap().id, original);
    let mut job = Delivery::new(&active, None, &HashSet::new(), Utc::now());
    job.format = ExportFormat::Zip;
    job.directory = tmp.path().to_path_buf();
    let result = job.export(api.clone(), &user, store.cache.clone()).await.unwrap();
    assert_eq!(result.exported_count, 1);
    assert!(Path::new(&result.output_path).is_file());
    api.delete_project(&first.id).await.unwrap();
    assert!(api.lookup(&key).await.unwrap().is_none());
}
