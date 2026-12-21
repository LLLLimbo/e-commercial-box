use super::files::checked_file;
use super::*;
use std::fs;

impl CacheManager {
    pub fn get_stats(&self, user_id: &str, now_override: Option<i64>) -> Result<CacheStats> {
        let now = now_override.unwrap_or_else(|| Utc::now().timestamp());
        let assets = self.valid_assets(user_id)?;
        let mut stats = CacheStats {
            cache_dir: self.current_cache_dir()?.to_string_lossy().to_string(),
            total_bytes: 0,
            total_count: assets.len(),
            redownloadable_bytes: 0,
            redownloadable_count: 0,
            expired_only_bytes: 0,
            expired_only_count: 0,
        };

        for asset in assets {
            let sz = asset.file_size.max(0) as u64;
            stats.total_bytes += sz;
            if asset.cloud_expires_at > now {
                stats.redownloadable_bytes += sz;
                stats.redownloadable_count += 1;
            } else {
                stats.expired_only_bytes += sz;
                stats.expired_only_count += 1;
            }
        }
        Ok(stats)
    }

    pub fn cleanup(
        &self,
        user: &str,
        mode: CacheCleanupMode,
        now: Option<i64>,
    ) -> Result<CacheCleanupResult> {
        let now = now.unwrap_or_else(|| Utc::now().timestamp());
        self.remove_where(user, |a| mode == CacheCleanupMode::All || a.cloud_expires_at > now)
    }

    pub fn remove_project(&self, user: &str, project: &str) -> Result<CacheCleanupResult> {
        self.remove_where(user, |a| a.project_id == project)
    }

    fn remove_where(
        &self,
        user: &str,
        filter: impl Fn(&CachedAssetRecord) -> bool,
    ) -> Result<CacheCleanupResult> {
        let base = self.cache_dir.read().map_err(|_| ToolboxError::Io("cache lock".into()))?;
        let mut result = CacheCleanupResult { freed_bytes: 0, deleted_count: 0 };
        for asset in self.db.list_cached_assets(user)?.iter().filter(|a| filter(a)) {
            let file = checked_file(&base, asset, false)?;
            let thumb = checked_file(&base, asset, true)?;
            if file.is_file() {
                fs::remove_file(file)?;
                result.freed_bytes += asset.file_size.max(0) as u64;
                result.deleted_count += 1;
            }
            if thumb.is_file() {
                fs::remove_file(thumb)?;
            }
            self.db.delete_cached_asset(user, &asset.asset_id)?;
        }
        Ok(result)
    }
}
