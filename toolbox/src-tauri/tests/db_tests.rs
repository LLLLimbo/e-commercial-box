use ozon_toolbox_lib::db::Database;
use ozon_toolbox_lib::models::{CachedAssetRecord, ProjectMirrorRecord};
use tempfile::tempdir;

#[test]
fn migrations_are_idempotent_and_create_required_tables() {
    let dir = tempdir().expect("create tempdir");
    let db_path = dir.path().join("toolbox.db");

    let db1 = Database::open(&db_path).expect("first open");
    let tables = db1.list_tables().expect("list tables");
    for expected in [
        "local_settings",
        "local_projects_mirror",
        "cached_assets",
        "read_announcements",
        "auth_fallback_secrets",
        "schema_migrations",
    ] {
        assert!(
            tables.contains(&expected.to_string()),
            "missing table {expected}, found {tables:?}"
        );
    }
    drop(db1);

    let db2 = Database::open(&db_path).expect("second open must be idempotent");
    let version = db2.schema_version().expect("schema version");
    assert!(version >= 1);
}

#[test]
fn local_settings_supports_global_and_user_scoped_keys() {
    let dir = tempdir().expect("create tempdir");
    let db = Database::open(dir.path().join("settings.db")).expect("open db");

    assert_eq!(db.get_setting("theme", None).expect("get"), None);
    db.set_setting("theme", "dark", None).expect("set global");
    assert_eq!(
        db.get_setting("theme", None).expect("get").map(|e| e.value),
        Some("dark".to_string())
    );

    db.set_setting("export_dir", "D:/ExportA", Some("user-a"))
        .expect("set user a");
    db.set_setting("export_dir", "E:/ExportB", Some("user-b"))
        .expect("set user b");

    assert_eq!(
        db.get_setting("export_dir", Some("user-a"))
            .expect("get a")
            .map(|e| e.value),
        Some("D:/ExportA".to_string())
    );
    assert_eq!(
        db.get_setting("export_dir", Some("user-b"))
            .expect("get b")
            .map(|e| e.value),
        Some("E:/ExportB".to_string())
    );
    assert_eq!(db.get_setting("export_dir", None).expect("get global"), None);
}

#[test]
fn project_mirror_strictly_isolates_by_user_id() {
    let dir = tempdir().expect("create tempdir");
    let db = Database::open(dir.path().join("projects.db")).expect("open db");

    let proj_a = ProjectMirrorRecord {
        project_id: "proj-1".to_string(),
        user_id: "user-a".to_string(),
        name: "Thermos 500ml".to_string(),
        hero_count: 5,
        detail_count: 2,
        cover_asset_id: Some("asset-1".to_string()),
        cloud_expires_at: 2_000_000_000,
        synced_at: 100,
    };
    let proj_b = ProjectMirrorRecord {
        project_id: "proj-1".to_string(),
        user_id: "user-b".to_string(),
        name: "User B Product".to_string(),
        hero_count: 3,
        detail_count: 0,
        cover_asset_id: None,
        cloud_expires_at: 2_000_000_000,
        synced_at: 200,
    };

    db.upsert_project_mirror(&proj_a).expect("upsert a");
    db.upsert_project_mirror(&proj_b).expect("upsert b");

    let list_a = db.list_project_mirrors("user-a").expect("list a");
    assert_eq!(list_a.len(), 1);
    assert_eq!(list_a[0].name, "Thermos 500ml");

    let list_b = db.list_project_mirrors("user-b").expect("list b");
    assert_eq!(list_b.len(), 1);
    assert_eq!(list_b[0].name, "User B Product");

    // Deleting proj-1 for user-a must NOT delete user-b's proj-1
    let deleted = db
        .delete_project_mirror("user-a", "proj-1")
        .expect("delete a");
    assert!(deleted);
    assert!(db.list_project_mirrors("user-a").expect("list a").is_empty());
    assert_eq!(db.list_project_mirrors("user-b").expect("list b").len(), 1);
}

#[test]
fn cached_assets_and_announcements_isolate_by_user_id() {
    let dir = tempdir().expect("create tempdir");
    let db = Database::open(dir.path().join("assets.db")).expect("open db");

    let asset_a = CachedAssetRecord {
        asset_id: "asset-1".to_string(),
        user_id: "user-a".to_string(),
        project_id: "proj-1".to_string(),
        sha256: "abc".repeat(21) + "a",
        local_rel_path: "originals/user-a/proj-1/asset-1.png".to_string(),
        thumb_rel_path: "thumbs/user-a/proj-1/asset-1.png".to_string(),
        file_size: 1024,
        mime_type: "image/png".to_string(),
        cloud_expires_at: 2_000_000_000,
        downloaded_at: 100,
        last_accessed_at: 100,
    };
    db.upsert_cached_asset(&asset_a).expect("upsert asset");

    assert!(db
        .get_cached_asset("user-a", "asset-1")
        .expect("get a")
        .is_some());
    assert!(db
        .get_cached_asset("user-b", "asset-1")
        .expect("get b")
        .is_none());

    db.mark_announcement_read("user-a", "ann-1", 500)
        .expect("mark read a");
    db.mark_announcement_read("user-a", "ann-1", 600)
        .expect("mark read a idempotent");

    let read_a = db.list_read_announcements("user-a").expect("list a");
    let read_b = db.list_read_announcements("user-b").expect("list b");
    assert_eq!(read_a.len(), 1);
    assert_eq!(read_a[0].announcement_id, "ann-1");
    assert!(read_b.is_empty());
}
