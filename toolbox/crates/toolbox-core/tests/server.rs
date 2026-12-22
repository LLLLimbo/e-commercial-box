use chrono::Utc;
use std::{collections::HashSet, path::Path, sync::Arc, time::Duration};
use tempfile::tempdir;
use tokio::{sync::mpsc, time::timeout};
use toolbox_core::{
    api::{Api, FirstScreen, Profile, Resume},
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

async fn sso_login(api: &Api, screen: FirstScreen) -> Profile {
    let flow = api.prepare_sso(screen).await.expect("prepare sso");
    let url = flow.auth_url.clone();
    let (cb, res) = tokio::join!(reqwest::get(url), api.complete_sso(flow));
    assert_eq!(cb.expect("simulate browser redirect").status(), 200);
    res.expect("complete sso")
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
    let api = Arc::new(Api::new(&origin, "windows-x86_64", auth.clone()).unwrap());
    let profile = sso_login(&api, FirstScreen::Register).await;
    assert!(!profile.has_password);
    let user = profile.id;
    assert_balance(&api, 0, 0, 0).await;
    api.set_password("TestPass123").await.expect("initial password setup");
    let code = std::env::var("TOOLBOX_TEST_CODE").unwrap();
    let key = uuid::Uuid::new_v4().to_string();
    for _ in 0..2 {
        assert_eq!(api.redeem(&code, &key).await.unwrap().added_quota, 10);
    }
    let api = Arc::new(Api::new(&origin, "windows-x86_64", auth.clone()).unwrap());
    assert!(matches!(api.restore().await.unwrap(),Resume::Online(profile) if profile.id==user));
    assert_balance(&api, 10, 0, 0).await;
    api.announcements().await.unwrap();
    api.support().await.unwrap();
    api.check_update().await.unwrap();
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
    assert_balance(&api, 9, 1, 0).await;
    let mut page = CopyPage::from(&waiting.sections[0]);
    page.editable_copy = "Бутылка 1 шт.".into();
    let confirmed = api.confirm(&initial.id, &[page]).await.unwrap();
    assert_eq!(initial.id, confirmed.id);
    let completed = wait_for(&api, &initial, Status::Completed).await;
    assert_eq!(completed.ready(), 1);
    assert_balance(&api, 9, 0, 1).await;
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
    assert_balance(&api, 8, 0, 2).await;
    normal_generation_from_clone(&api, &active).await;
    assert_balance(&api, 3, 0, 7).await;
    cancellation_releases_only_the_remaining_hold(&api, &active.id).await;
    let history = api.ledger(1).await.unwrap();
    assert_eq!(history.items.iter().filter(|e| e.change_type == "deduct").count(), 7);
    assert!(history.items.iter().any(|e| e.change_type == "release"));
    api.delete_project(&first.id).await.unwrap();
    assert!(api.lookup(&key).await.unwrap().is_none());
    api.change_password("TestPass123", "ChangedPass321").await.unwrap();
    api.logout().await.unwrap();
    let next = Api::new(&origin, "macos-aarch64", auth).unwrap();
    assert!(matches!(next.restore().await.unwrap(), Resume::SignedOut));
    let again = sso_login(&next, FirstScreen::SignIn).await;
    assert_eq!(again.id, user);
    assert!(again.has_password);
    next.logout().await.unwrap();
}

async fn normal_generation_from_clone(api: &Arc<Api>, active: &toolbox_core::project::Project) {
    let clone = api.clone_project(&active.id, &uuid::Uuid::new_v4().to_string()).await.unwrap();
    assert_ne!(clone.id, active.id);
    assert!(clone.sections.is_empty());
    let mut draft = clone.as_draft();
    assert_eq!(draft.sources.len(), 1);
    assert!(draft.sources[0].uploaded());
    assert_ne!(draft.sources[0].reference.asset_id, active.as_draft().sources[0].reference.asset_id);
    draft.advanced_mode = false;
    draft.hero_count = 5;
    let prepared = api.prepare(&mut draft, |_| panic!("already uploaded")).await.unwrap();
    assert_eq!(prepared.id, clone.id);
    let brief = api.analyze(&clone.id).await.unwrap();
    assert!(brief.ozon_analysis.is_some());
    let key = uuid::Uuid::new_v4().to_string();
    let initial = api.start_run(&clone.id, &key).await.unwrap();
    let done = wait_for(api, &initial, Status::Completed).await;
    assert_eq!(done.ready(), 5);
    assert_eq!(done.deducted_quota, 5);
    assert_eq!(api.lookup(&key).await.unwrap().unwrap().id, initial.id);
    let original = api.project(&active.id).await.unwrap();
    assert_eq!(original.ordered()[0].active().unwrap().id, active.ordered()[0].active().unwrap().id);
    api.delete_project(&clone.id).await.unwrap();
}

async fn assert_balance(api: &Api, available: i64, frozen: i64, generated: i64) {
    let summary = api.quota().await.unwrap();
    assert_eq!(
        (summary.available_quota, summary.frozen_quota, summary.total_generated),
        (available, frozen, generated)
    );
}

async fn cancellation_releases_only_the_remaining_hold(api: &Arc<Api>, original: &str) {
    let copy = api.clone_project(original, &uuid::Uuid::new_v4().to_string()).await.unwrap();
    let run = api.start_run(&copy.id, &uuid::Uuid::new_v4().to_string()).await.unwrap();
    wait_for(api, &run, Status::WaitingPrompts).await;
    assert_balance(api, 2, 1, 7).await;
    let canceled = api.cancel(&run.id).await.unwrap();
    assert_eq!(canceled.status, Status::Canceled);
    assert_balance(api, 3, 0, 7).await;
    assert!(api.active_runs().await.unwrap().iter().all(|active| active.run_id != run.id));
    api.delete_project(&copy.id).await.unwrap();
}
