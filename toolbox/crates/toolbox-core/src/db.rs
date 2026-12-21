mod account;
mod assets;
use crate::error::{Result, ToolboxError};
use crate::models::{CachedAssetRecord, LocalSettingEntry, ReadAnnouncementRecord};
use chrono::Utc;
use rusqlite::{Connection, OptionalExtension, params};
use serde::{Deserialize, Serialize};
use std::path::Path;
use std::sync::Mutex;

const READ_ANNOUNCEMENTS_KEY: &str = "read_announcements";
const AUTH_FALLBACK_SECRET_KEY: &str = "auth_fallback_secret";

const MIGRATION_V1_SQL: &str = r#"
CREATE TABLE IF NOT EXISTS local_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS cached_assets (
    asset_id         TEXT NOT NULL,
    user_id          TEXT NOT NULL,
    project_id       TEXT NOT NULL,
    sha256           TEXT NOT NULL,
    local_rel_path   TEXT NOT NULL,
    thumb_rel_path   TEXT NOT NULL,
    file_size        INTEGER NOT NULL,
    mime_type        TEXT NOT NULL,
    cloud_expires_at INTEGER NOT NULL,
    downloaded_at    INTEGER NOT NULL,
    last_accessed_at INTEGER NOT NULL,
    PRIMARY KEY (asset_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_cached_assets_project ON cached_assets(user_id, project_id);
"#;

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct RawFallbackSecret {
    pub user_id: String,
    pub nonce_b64: String,
    pub ciphertext_b64: String,
    pub updated_at: i64,
}

pub struct Database {
    conn: Mutex<Connection>,
}

impl Database {
    pub fn open<P: AsRef<Path>>(path: P) -> Result<Self> {
        let path_ref = path.as_ref();
        if let Some(parent) = path_ref.parent()
            && !parent.as_os_str().is_empty()
        {
            std::fs::create_dir_all(parent)?;
        }
        let mut conn = Connection::open(path_ref)?;
        conn.execute_batch(
            "PRAGMA journal_mode = WAL;
             PRAGMA foreign_keys = ON;
             PRAGMA busy_timeout = 5000;",
        )?;
        Self::run_migrations(&mut conn)?;
        Ok(Self { conn: Mutex::new(conn) })
    }

    fn run_migrations(conn: &mut Connection) -> Result<()> {
        conn.execute_batch(
            "CREATE TABLE IF NOT EXISTS schema_migrations (
                version    INTEGER PRIMARY KEY,
                applied_at INTEGER NOT NULL
            );",
        )?;

        let current: i64 = conn
            .query_row("SELECT COALESCE(MAX(version), 0) FROM schema_migrations", [], |row| row.get(0))
            .unwrap_or(0);

        if current < 1 {
            let tx = conn.transaction()?;
            tx.execute_batch(MIGRATION_V1_SQL)?;
            tx.execute(
                "INSERT INTO schema_migrations (version, applied_at) VALUES (?1, ?2)",
                params![1_i64, Utc::now().timestamp()],
            )?;
            tx.commit()?;
        }
        Ok(())
    }

    pub(crate) fn lock_conn(&self) -> Result<std::sync::MutexGuard<'_, Connection>> {
        self.conn.lock().map_err(|_| ToolboxError::Database("sqlite mutex poisoned".to_string()))
    }

    fn scoped_setting_key(key: &str, user_id: Option<&str>) -> String {
        match user_id {
            Some(uid) if !uid.trim().is_empty() => format!("user:{uid}:{key}"),
            _ => key.to_string(),
        }
    }

    pub fn list_tables(&self) -> Result<Vec<String>> {
        let conn = self.lock_conn()?;
        let mut stmt =
            conn.prepare("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name ASC")?;
        let rows = stmt.query_map([], |row| row.get::<_, String>(0))?;
        let mut out = Vec::new();
        for item in rows {
            out.push(item?);
        }
        Ok(out)
    }

    pub fn schema_version(&self) -> Result<i64> {
        let conn = self.lock_conn()?;
        let version =
            conn.query_row("SELECT COALESCE(MAX(version), 0) FROM schema_migrations", [], |row| row.get(0))?;
        Ok(version)
    }

    pub fn get_setting(&self, key: &str, user_id: Option<&str>) -> Result<Option<LocalSettingEntry>> {
        let scoped = Self::scoped_setting_key(key, user_id);
        let conn = self.lock_conn()?;
        let entry = conn
            .query_row(
                "SELECT key, value, updated_at FROM local_settings WHERE key = ?1",
                params![scoped],
                |row| {
                    Ok(LocalSettingEntry {
                        key: key.to_string(),
                        value: row.get(1)?,
                        updated_at: row.get(2)?,
                    })
                },
            )
            .optional()?;
        Ok(entry)
    }

    pub fn set_setting(&self, key: &str, value: &str, user_id: Option<&str>) -> Result<LocalSettingEntry> {
        if key.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("setting key cannot be empty".into()));
        }
        let scoped = Self::scoped_setting_key(key, user_id);
        let now = Utc::now().timestamp();
        let conn = self.lock_conn()?;
        conn.execute(
            "INSERT INTO local_settings (key, value, updated_at)
             VALUES (?1, ?2, ?3)
             ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at",
            params![scoped, value, now],
        )?;
        Ok(LocalSettingEntry { key: key.to_string(), value: value.to_string(), updated_at: now })
    }

    pub fn delete_setting(&self, key: &str, user_id: Option<&str>) -> Result<()> {
        let scoped = Self::scoped_setting_key(key, user_id);
        let conn = self.lock_conn()?;
        conn.execute("DELETE FROM local_settings WHERE key = ?1", params![scoped])?;
        Ok(())
    }
}
