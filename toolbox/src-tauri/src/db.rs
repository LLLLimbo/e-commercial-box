use crate::error::{Result, ToolboxError};
use crate::models::{
    CachedAssetRecord, LocalSettingEntry, ProjectMirrorRecord, ReadAnnouncementRecord,
};
use chrono::Utc;
use rusqlite::{params, Connection, OptionalExtension};
use std::path::Path;
use std::sync::Mutex;

const MIGRATION_V1_SQL: &str = r#"
CREATE TABLE IF NOT EXISTS local_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS local_projects_mirror (
    project_id       TEXT NOT NULL,
    user_id          TEXT NOT NULL,
    name             TEXT NOT NULL,
    hero_count       INTEGER NOT NULL,
    detail_count     INTEGER NOT NULL,
    cover_asset_id   TEXT,
    cloud_expires_at INTEGER NOT NULL,
    synced_at        INTEGER NOT NULL,
    PRIMARY KEY (project_id, user_id)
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

CREATE TABLE IF NOT EXISTS read_announcements (
    user_id         TEXT NOT NULL,
    announcement_id TEXT NOT NULL,
    read_at         INTEGER NOT NULL,
    PRIMARY KEY (user_id, announcement_id)
);

CREATE TABLE IF NOT EXISTS auth_fallback_secrets (
    user_id        TEXT PRIMARY KEY,
    nonce_b64      TEXT NOT NULL,
    ciphertext_b64 TEXT NOT NULL,
    updated_at     INTEGER NOT NULL
);
"#;

#[derive(Debug, Clone)]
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
        if let Some(parent) = path_ref.parent() {
            if !parent.as_os_str().is_empty() {
                std::fs::create_dir_all(parent)?;
            }
        }
        let mut conn = Connection::open(path_ref)?;
        conn.execute_batch(
            "PRAGMA journal_mode = WAL;
             PRAGMA foreign_keys = ON;
             PRAGMA busy_timeout = 5000;",
        )?;
        Self::run_migrations(&mut conn)?;
        Ok(Self {
            conn: Mutex::new(conn),
        })
    }

    fn run_migrations(conn: &mut Connection) -> Result<()> {
        conn.execute_batch(
            "CREATE TABLE IF NOT EXISTS schema_migrations (
                version    INTEGER PRIMARY KEY,
                applied_at INTEGER NOT NULL
            );",
        )?;

        let current: i64 = conn
            .query_row(
                "SELECT COALESCE(MAX(version), 0) FROM schema_migrations",
                [],
                |row| row.get(0),
            )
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

    fn lock_conn(&self) -> Result<std::sync::MutexGuard<'_, Connection>> {
        self.conn
            .lock()
            .map_err(|_| ToolboxError::Database("sqlite mutex poisoned".to_string()))
    }

    fn scoped_setting_key(key: &str, user_id: Option<&str>) -> String {
        match user_id {
            Some(uid) if !uid.trim().is_empty() => format!("user:{uid}:{key}"),
            _ => key.to_string(),
        }
    }

    pub fn list_tables(&self) -> Result<Vec<String>> {
        let conn = self.lock_conn()?;
        let mut stmt = conn
            .prepare("SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name ASC")?;
        let rows = stmt.query_map([], |row| row.get::<_, String>(0))?;
        let mut out = Vec::new();
        for item in rows {
            out.push(item?);
        }
        Ok(out)
    }

    pub fn schema_version(&self) -> Result<i64> {
        let conn = self.lock_conn()?;
        let version = conn.query_row(
            "SELECT COALESCE(MAX(version), 0) FROM schema_migrations",
            [],
            |row| row.get(0),
        )?;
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

    pub fn set_setting(
        &self,
        key: &str,
        value: &str,
        user_id: Option<&str>,
    ) -> Result<LocalSettingEntry> {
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
        Ok(LocalSettingEntry {
            key: key.to_string(),
            value: value.to_string(),
            updated_at: now,
        })
    }

    pub fn delete_setting(&self, key: &str, user_id: Option<&str>) -> Result<()> {
        let scoped = Self::scoped_setting_key(key, user_id);
        let conn = self.lock_conn()?;
        conn.execute("DELETE FROM local_settings WHERE key = ?1", params![scoped])?;
        Ok(())
    }

    pub fn upsert_project_mirror(&self, record: &ProjectMirrorRecord) -> Result<()> {
        if record.user_id.trim().is_empty() || record.project_id.trim().is_empty() {
            return Err(ToolboxError::InvalidInput(
                "user_id and project_id are required".into(),
            ));
        }
        let conn = self.lock_conn()?;
        conn.execute(
            "INSERT INTO local_projects_mirror (
                project_id, user_id, name, hero_count, detail_count,
                cover_asset_id, cloud_expires_at, synced_at
             ) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)
             ON CONFLICT(project_id, user_id) DO UPDATE SET
                name = excluded.name,
                hero_count = excluded.hero_count,
                detail_count = excluded.detail_count,
                cover_asset_id = excluded.cover_asset_id,
                cloud_expires_at = excluded.cloud_expires_at,
                synced_at = excluded.synced_at",
            params![
                record.project_id,
                record.user_id,
                record.name,
                record.hero_count,
                record.detail_count,
                record.cover_asset_id,
                record.cloud_expires_at,
                record.synced_at,
            ],
        )?;
        Ok(())
    }

    pub fn list_project_mirrors(&self, user_id: &str) -> Result<Vec<ProjectMirrorRecord>> {
        let conn = self.lock_conn()?;
        let mut stmt = conn.prepare(
            "SELECT project_id, user_id, name, hero_count, detail_count,
                    cover_asset_id, cloud_expires_at, synced_at
             FROM local_projects_mirror
             WHERE user_id = ?1
             ORDER BY synced_at DESC, project_id ASC",
        )?;
        let rows = stmt.query_map(params![user_id], |row| {
            Ok(ProjectMirrorRecord {
                project_id: row.get(0)?,
                user_id: row.get(1)?,
                name: row.get(2)?,
                hero_count: row.get(3)?,
                detail_count: row.get(4)?,
                cover_asset_id: row.get(5)?,
                cloud_expires_at: row.get(6)?,
                synced_at: row.get(7)?,
            })
        })?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }

    pub fn delete_project_mirror(&self, user_id: &str, project_id: &str) -> Result<bool> {
        let conn = self.lock_conn()?;
        let affected = conn.execute(
            "DELETE FROM local_projects_mirror WHERE user_id = ?1 AND project_id = ?2",
            params![user_id, project_id],
        )?;
        Ok(affected > 0)
    }

    pub fn upsert_cached_asset(&self, record: &CachedAssetRecord) -> Result<()> {
        if record.user_id.trim().is_empty() || record.asset_id.trim().is_empty() {
            return Err(ToolboxError::InvalidInput(
                "user_id and asset_id are required".into(),
            ));
        }
        let conn = self.lock_conn()?;
        conn.execute(
            "INSERT INTO cached_assets (
                asset_id, user_id, project_id, sha256, local_rel_path, thumb_rel_path,
                file_size, mime_type, cloud_expires_at, downloaded_at, last_accessed_at
             ) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11)
             ON CONFLICT(asset_id, user_id) DO UPDATE SET
                project_id = excluded.project_id,
                sha256 = excluded.sha256,
                local_rel_path = excluded.local_rel_path,
                thumb_rel_path = excluded.thumb_rel_path,
                file_size = excluded.file_size,
                mime_type = excluded.mime_type,
                cloud_expires_at = excluded.cloud_expires_at,
                downloaded_at = excluded.downloaded_at,
                last_accessed_at = excluded.last_accessed_at",
            params![
                record.asset_id,
                record.user_id,
                record.project_id,
                record.sha256,
                record.local_rel_path,
                record.thumb_rel_path,
                record.file_size,
                record.mime_type,
                record.cloud_expires_at,
                record.downloaded_at,
                record.last_accessed_at,
            ],
        )?;
        Ok(())
    }

    fn map_cached_asset(row: &rusqlite::Row<'_>) -> rusqlite::Result<CachedAssetRecord> {
        Ok(CachedAssetRecord {
            asset_id: row.get(0)?,
            user_id: row.get(1)?,
            project_id: row.get(2)?,
            sha256: row.get(3)?,
            local_rel_path: row.get(4)?,
            thumb_rel_path: row.get(5)?,
            file_size: row.get(6)?,
            mime_type: row.get(7)?,
            cloud_expires_at: row.get(8)?,
            downloaded_at: row.get(9)?,
            last_accessed_at: row.get(10)?,
        })
    }

    pub fn get_cached_asset(
        &self,
        user_id: &str,
        asset_id: &str,
    ) -> Result<Option<CachedAssetRecord>> {
        let conn = self.lock_conn()?;
        let row = conn
            .query_row(
                "SELECT asset_id, user_id, project_id, sha256, local_rel_path, thumb_rel_path,
                        file_size, mime_type, cloud_expires_at, downloaded_at, last_accessed_at
                 FROM cached_assets
                 WHERE user_id = ?1 AND asset_id = ?2",
                params![user_id, asset_id],
                Self::map_cached_asset,
            )
            .optional()?;
        Ok(row)
    }

    pub fn list_cached_assets(&self, user_id: &str) -> Result<Vec<CachedAssetRecord>> {
        let conn = self.lock_conn()?;
        let mut stmt = conn.prepare(
            "SELECT asset_id, user_id, project_id, sha256, local_rel_path, thumb_rel_path,
                    file_size, mime_type, cloud_expires_at, downloaded_at, last_accessed_at
             FROM cached_assets
             WHERE user_id = ?1
             ORDER BY downloaded_at DESC",
        )?;
        let rows = stmt.query_map(params![user_id], Self::map_cached_asset)?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }

    pub fn touch_cached_asset(
        &self,
        user_id: &str,
        asset_id: &str,
        accessed_at: i64,
    ) -> Result<()> {
        let conn = self.lock_conn()?;
        conn.execute(
            "UPDATE cached_assets SET last_accessed_at = ?3 WHERE user_id = ?1 AND asset_id = ?2",
            params![user_id, asset_id, accessed_at],
        )?;
        Ok(())
    }

    pub fn delete_cached_asset(&self, user_id: &str, asset_id: &str) -> Result<bool> {
        let conn = self.lock_conn()?;
        let affected = conn.execute(
            "DELETE FROM cached_assets WHERE user_id = ?1 AND asset_id = ?2",
            params![user_id, asset_id],
        )?;
        Ok(affected > 0)
    }

    pub fn mark_announcement_read(
        &self,
        user_id: &str,
        announcement_id: &str,
        read_at: i64,
    ) -> Result<()> {
        if user_id.trim().is_empty() || announcement_id.trim().is_empty() {
            return Err(ToolboxError::InvalidInput(
                "user_id and announcement_id are required".into(),
            ));
        }
        let conn = self.lock_conn()?;
        conn.execute(
            "INSERT INTO read_announcements (user_id, announcement_id, read_at)
             VALUES (?1, ?2, ?3)
             ON CONFLICT(user_id, announcement_id) DO NOTHING",
            params![user_id, announcement_id, read_at],
        )?;
        Ok(())
    }

    pub fn list_read_announcements(&self, user_id: &str) -> Result<Vec<ReadAnnouncementRecord>> {
        let conn = self.lock_conn()?;
        let mut stmt = conn.prepare(
            "SELECT user_id, announcement_id, read_at
             FROM read_announcements
             WHERE user_id = ?1
             ORDER BY read_at DESC",
        )?;
        let rows = stmt.query_map(params![user_id], |row| {
            Ok(ReadAnnouncementRecord {
                user_id: row.get(0)?,
                announcement_id: row.get(1)?,
                read_at: row.get(2)?,
            })
        })?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }

    pub fn upsert_fallback_secret(
        &self,
        user_id: &str,
        nonce_b64: &str,
        ciphertext_b64: &str,
        updated_at: i64,
    ) -> Result<()> {
        let conn = self.lock_conn()?;
        conn.execute(
            "INSERT INTO auth_fallback_secrets (user_id, nonce_b64, ciphertext_b64, updated_at)
             VALUES (?1, ?2, ?3, ?4)
             ON CONFLICT(user_id) DO UPDATE SET
                nonce_b64 = excluded.nonce_b64,
                ciphertext_b64 = excluded.ciphertext_b64,
                updated_at = excluded.updated_at",
            params![user_id, nonce_b64, ciphertext_b64, updated_at],
        )?;
        Ok(())
    }

    pub fn get_raw_fallback_secret(&self, user_id: &str) -> Result<Option<RawFallbackSecret>> {
        let conn = self.lock_conn()?;
        let row = conn
            .query_row(
                "SELECT user_id, nonce_b64, ciphertext_b64, updated_at
                 FROM auth_fallback_secrets WHERE user_id = ?1",
                params![user_id],
                |row| {
                    Ok(RawFallbackSecret {
                        user_id: row.get(0)?,
                        nonce_b64: row.get(1)?,
                        ciphertext_b64: row.get(2)?,
                        updated_at: row.get(3)?,
                    })
                },
            )
            .optional()?;
        Ok(row)
    }

    pub fn delete_fallback_secret(&self, user_id: &str) -> Result<()> {
        let conn = self.lock_conn()?;
        conn.execute(
            "DELETE FROM auth_fallback_secrets WHERE user_id = ?1",
            params![user_id],
        )?;
        Ok(())
    }
}
