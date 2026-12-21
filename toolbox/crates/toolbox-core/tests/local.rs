use std::{fs, sync::Arc};
use tempfile::tempdir;
use toolbox_core::{
    cache_manager::CacheManager,
    db::Database,
    local::{Pending, Storage, ViewState},
    models::{CacheCleanupMode, CachedAssetRecord},
    project::{Draft, Project},
};

#[test]
fn snapshot_includes_wal_is_once_only_and_drafts_are_scoped() {
    let root = tempdir().unwrap();
    let db_path = root.path().join("toolbox.db");
    let old = Database::open(&db_path).unwrap();
    old.set_setting("theme", "dark", None).unwrap();
    let store = Storage::open(root.path(), &root.path().join("cache")).unwrap();
    assert_eq!(store.db.schema_version().unwrap(), 2);
    let backup = Database::open(root.path().join("toolbox.pre-gpui.db")).unwrap();
    assert_eq!(backup.schema_version().unwrap(), 1);
    assert_eq!(backup.get_setting("theme", None).unwrap().unwrap().value, "dark");
    let mut d = Draft::default();
    d.product.title = "耳机".into();
    let u = store.account("one").unwrap();
    u.save(&d).unwrap();
    let mut view = ViewState::new(&d.id);
    view.zoom = 1.5;
    u.save(&view).unwrap();
    u.select(&d.id).unwrap();
    store.db.set_setting("theme", "light", None).unwrap();
    drop(store);
    let store = Storage::open(root.path(), &root.path().join("cache")).unwrap();
    let state = store.account("one").unwrap().read().unwrap();
    assert_eq!(state.selected, d.id);
    assert_eq!(state.views[&d.id].zoom, 1.5);
    assert_eq!(state.drafts[0], d);
    let other = store.account("two").unwrap().read().unwrap();
    assert!(other.drafts.is_empty() && other.views.is_empty() && other.selected.is_empty());
    assert_eq!(backup.get_setting("theme", None).unwrap().unwrap().value, "dark");
    assert_eq!(old.get_setting("theme", None).unwrap().unwrap().value, "light");
}

#[test]
fn intent_survives_restart_and_only_accepted_run_consumes_draft() {
    let root = tempdir().unwrap();
    let store = Storage::open(root.path(), &root.path().join("cache")).unwrap();
    let u = store.account("one").unwrap();
    let d = Draft { project_id: Some("p".into()), ..Default::default() };
    u.save(&d).unwrap();
    let pending = Pending::new("p", None, Some(&d.id));
    u.save(&pending).unwrap();
    assert_eq!(u.read().unwrap().pending[0].key, pending.key);
    let run=serde_json::from_str(r#"{"id":"r","projectId":"p","runType":"create","status":"PENDING","updatedAt":"2026-10-01T00:00:00Z"}"#).unwrap();
    u.accept(&pending, &run).unwrap();
    let state = u.read().unwrap();
    assert!(state.pending.is_empty() && state.drafts.is_empty());
    assert_eq!(state.runs[0].id, "r");
    let mut finished = run.clone();
    finished.status = toolbox_core::run::Status::Completed;
    u.save(&finished).unwrap();
    u.accept(&pending, &run).unwrap();
    assert_eq!(u.read().unwrap().runs[0].status, finished.status);
    u.save(&Project { id: "p".into(), ..Default::default() }).unwrap();
    u.delete_project("p").unwrap();
    let state = u.read().unwrap();
    assert!(state.projects.is_empty() && state.runs.is_empty());
}

#[test]
fn mismatched_cached_paths_are_never_read_or_deleted() {
    let root = tempdir().unwrap();
    let db = Arc::new(Database::open(":memory:").unwrap());
    let cache = CacheManager::new(db.clone(), root.path().join("cache")).unwrap();
    let victim = root.path().join("private.png");
    fs::write(&victim, "protected").unwrap();
    let rec = CachedAssetRecord {
        user_id: "u".into(),
        project_id: "p".into(),
        asset_id: "a".into(),
        local_rel_path: "../private.png".into(),
        thumb_rel_path: "../private.png".into(),
        mime_type: "image/png".into(),
        sha256: "".into(),
        file_size: 9,
        downloaded_at: 1,
        last_accessed_at: 1,
        cloud_expires_at: 100,
    };
    db.upsert_cached_asset(&rec).unwrap();
    assert!(cache.resolve_asset("u", "a").is_err());
    assert!(cache.cleanup("u", CacheCleanupMode::All, None).is_err());
    assert_eq!(fs::read(&victim).unwrap(), b"protected");
}

#[test]
fn changing_the_main_image_of_a_cloud_copy_preserves_the_original_and_other_accounts() {
    use toolbox_core::project::Source;
    let root = tempdir().unwrap();
    let store = Storage::open(root.path(), &root.path().join("cache")).unwrap();
    let a = store.account("a").unwrap();
    let b = store.account("b").unwrap();
    let original = root.path().join("camera.jpg");
    image::RgbImage::new(90, 120).save(&original).unwrap();

    let mut d = Draft { project_id: Some("cloud".into()), ..Default::default() };
    d.sources = vec![Source::remote("front"), Source::remote("back")];
    d.sources[1].name = "背面.jpg".into();
    assert!(d.make_main(1).is_err());
    for source in &mut d.sources {
        *source = a.copy_source(&d.id, source, &original).unwrap();
    }
    let second = b.copy_source(&d.id, &d.sources[0], &original).unwrap();
    d.make_main(1).unwrap();
    assert_eq!(d.sources[0].name, "背面.jpg");
    assert!(d.project_id.is_none() && d.sources.iter().all(|s| !s.uploaded()));
    assert!(d.validate().is_ok());
    let managed = d.sources[0].path.as_ref().unwrap();
    assert_ne!(managed, &original);
    assert_eq!(fs::read(managed).unwrap(), fs::read(&original).unwrap());
    a.save(&d).unwrap();
    a.remove::<Draft>(&d.id).unwrap();
    assert!(!managed.exists());
    assert!(original.exists() && second.path.unwrap().exists());
    assert!(a.copy_source("../bad", &Source::remote("bad"), &original).is_err());
}
