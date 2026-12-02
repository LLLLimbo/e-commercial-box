use ozon_toolbox_lib::auth_store::{
    AuthStore, EncryptedSqliteBackend, InMemorySecretBackend, SecretBackend,
};
use ozon_toolbox_lib::db::Database;
use ozon_toolbox_lib::error::ToolboxError;
use ozon_toolbox_lib::models::AuthTokensPayload;
use std::sync::Arc;
use tempfile::tempdir;

#[test]
fn in_memory_auth_store_saves_loads_and_clears_per_user() {
    let dir = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(dir.path().join("auth.db")).expect("open db"));
    let store = AuthStore::with_backend(db, Arc::new(InMemorySecretBackend::default()));

    store
        .save_tokens(AuthTokensPayload {
            user_id: "u-1".to_string(),
            refresh_token: "rt-secret-u1".to_string(),
            access_token: Some("at-u1".to_string()),
        })
        .expect("save u1");

    store
        .save_tokens(AuthTokensPayload {
            user_id: "u-2".to_string(),
            refresh_token: "rt-secret-u2".to_string(),
            access_token: Some("at-u2".to_string()),
        })
        .expect("save u2");

    // Without user_id, loads last active user (u-2)
    let loaded_active = store.load_tokens(None).expect("load active").expect("some");
    assert_eq!(loaded_active.user_id, "u-2");
    assert_eq!(loaded_active.refresh_token, "rt-secret-u2");
    assert_eq!(loaded_active.access_token.as_deref(), Some("at-u2"));

    // Explicit user_id loads u-1
    let loaded_u1 = store
        .load_tokens(Some("u-1"))
        .expect("load u1")
        .expect("some u1");
    assert_eq!(loaded_u1.refresh_token, "rt-secret-u1");

    // Clear u-2 leaves u-1 intact
    store.clear_tokens(Some("u-2")).expect("clear u2");
    assert!(store.load_tokens(Some("u-2")).expect("load u2").is_none());
    assert!(store.load_tokens(Some("u-1")).expect("load u1").is_some());
}

#[test]
fn encrypted_sqlite_fallback_encrypts_refresh_token_and_never_stores_plaintext() {
    let dir = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(dir.path().join("fallback.db")).expect("open db"));
    let backend = Arc::new(EncryptedSqliteBackend::new(
        db.clone(),
        [0x42u8; 32],
    ));
    let store = AuthStore::with_backend(db.clone(), backend);

    let secret = "refresh_token_super_sensitive_999999";
    store
        .save_tokens(AuthTokensPayload {
            user_id: "u-enc".to_string(),
            refresh_token: secret.to_string(),
            access_token: Some("access_mem_only".to_string()),
        })
        .expect("save encrypted");

    // Verify raw SQLite ciphertext does not contain plaintext token
    let raw_row = db
        .get_raw_fallback_secret("u-enc")
        .expect("query raw")
        .expect("row exists");
    assert!(!raw_row.ciphertext_b64.contains(secret));
    assert!(!raw_row.ciphertext_b64.is_empty());

    // Simulate process restart by dropping access_token memory (new AuthStore on same DB)
    let restarted = AuthStore::with_backend(
        db.clone(),
        Arc::new(EncryptedSqliteBackend::new(db.clone(), [0x42u8; 32])),
    );
    let restored = restarted
        .load_tokens(Some("u-enc"))
        .expect("load")
        .expect("restored");
    assert_eq!(restored.refresh_token, secret);
    assert_eq!(restored.access_token, None);

    restarted.clear_tokens(Some("u-enc")).expect("clear");
    assert!(restarted
        .load_tokens(Some("u-enc"))
        .expect("after clear")
        .is_none());
}

struct FailingKeyringBackend;

impl SecretBackend for FailingKeyringBackend {
    fn set(&self, _user_id: &str, _secret: &str) -> ozon_toolbox_lib::error::Result<()> {
        Err(ToolboxError::SecretStore("mock keyring unavailable".into()))
    }
    fn get(&self, _user_id: &str) -> ozon_toolbox_lib::error::Result<Option<String>> {
        Err(ToolboxError::SecretStore("mock keyring unavailable".into()))
    }
    fn delete(&self, _user_id: &str) -> ozon_toolbox_lib::error::Result<()> {
        Err(ToolboxError::SecretStore("mock keyring unavailable".into()))
    }
}

#[test]
fn primary_keyring_failure_automatically_degrades_to_encrypted_sqlite_fallback() {
    let dir = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(dir.path().join("degrade.db")).expect("open db"));
    let fallback = Arc::new(EncryptedSqliteBackend::new(db.clone(), [0x11u8; 32]));
    let store = AuthStore::with_primary_and_fallback(
        db,
        Arc::new(FailingKeyringBackend),
        fallback,
    );

    store
        .save_tokens(AuthTokensPayload {
            user_id: "u-deg".to_string(),
            refresh_token: "rt-degraded".to_string(),
            access_token: None,
        })
        .expect("save degrades cleanly");

    let loaded = store
        .load_tokens(Some("u-deg"))
        .expect("load degrades cleanly")
        .expect("some");
    assert_eq!(loaded.refresh_token, "rt-degraded");

    store.clear_tokens(Some("u-deg")).expect("clear");
    assert!(store.load_tokens(Some("u-deg")).expect("after clear").is_none());
}
