use super::*;
impl Database {
    pub fn upsert_cached_asset(&self, record: &CachedAssetRecord) -> Result<()> {
        if record.user_id.trim().is_empty() || record.asset_id.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("user_id and asset_id are required".into()));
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

    pub fn get_cached_asset(&self, user_id: &str, asset_id: &str) -> Result<Option<CachedAssetRecord>> {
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

    pub fn touch_cached_asset(&self, user_id: &str, asset_id: &str, accessed_at: i64) -> Result<()> {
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
}
