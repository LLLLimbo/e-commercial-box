mod migrate;
use crate::db::Database;
use crate::error::{Result, ToolboxError};
use crate::models::{
    CacheChangeDirResult, CacheCleanupMode, CacheCleanupResult, CacheResolveResult, CacheStats,
    CacheStoreRequest, CachedAssetRecord, CachedAssetResult,
};
use chrono::Utc;
use futures_util::StreamExt;
use image::ImageFormat;
use image::imageops::FilterType;
use sha2::{Digest, Sha256};
use std::path::{Path, PathBuf};
use std::sync::{Arc, RwLock};
use tokio::io::AsyncWriteExt;
use uuid::Uuid;

const SETTING_CACHE_DIR: &str = "cache_dir";
const THUMBNAIL_WIDTH: u32 = 320;

mod files;
mod maintenance;
mod protocol;
use files::safe_parent;
use files::{build_cached_result, ext_from_mime};
use protocol::validate_safe_segment;
pub use protocol::{AssetRequestKind, ParsedAssetUri, parse_ozon_asset_uri};
pub struct CacheManager {
    db: Arc<Database>,
    cache_dir: RwLock<PathBuf>,
    http: reqwest::Client,
}

impl CacheManager {
    pub fn new(db: Arc<Database>, default_cache_dir: PathBuf) -> Result<Self> {
        let active_dir = match db.get_setting(SETTING_CACHE_DIR, None)? {
            Some(entry) if !entry.value.trim().is_empty() => PathBuf::from(entry.value),
            _ => default_cache_dir,
        };
        Self::ensure_cache_subdirs(&active_dir)?;
        let http = reqwest::Client::builder().timeout(std::time::Duration::from_secs(120)).build()?;

        Ok(Self { db, cache_dir: RwLock::new(active_dir), http })
    }

    pub fn current_cache_dir(&self) -> Result<PathBuf> {
        self.cache_dir
            .read()
            .map(|g| g.clone())
            .map_err(|_| ToolboxError::Io("cache_dir lock poisoned".into()))
    }

    fn ensure_cache_subdirs(base: &Path) -> Result<()> {
        std::fs::create_dir_all(base.join("originals"))?;
        std::fs::create_dir_all(base.join("thumbs"))?;
        std::fs::create_dir_all(base.join("tmp"))?;
        Ok(())
    }

    pub async fn store_from_url(&self, req: CacheStoreRequest) -> Result<CachedAssetResult> {
        validate_safe_segment(&req.user_id)?;
        validate_safe_segment(&req.project_id)?;
        validate_safe_segment(&req.asset_id)?;
        if !req.url.starts_with("http://") && !req.url.starts_with("https://") {
            return Err(ToolboxError::InvalidInput("asset download url must be http or https".into()));
        }

        let base_dir = self.current_cache_dir()?;
        Self::ensure_cache_subdirs(&base_dir)?;

        let tmp_path = base_dir.join("tmp").join(format!("{}.part", Uuid::new_v4()));
        safe_parent(&base_dir, &tmp_path)?;
        let download_res = self.stream_download(&req.url, &tmp_path).await;
        let (detected_mime, actual_sha, file_size) = match download_res {
            Ok(info) => info,
            Err(e) => {
                let _ = tokio::fs::remove_file(&tmp_path).await;
                return Err(e);
            }
        };

        if let Some(expected) = &req.expected_sha256
            && !expected.eq_ignore_ascii_case(&actual_sha)
        {
            let _ = tokio::fs::remove_file(&tmp_path).await;
            return Err(ToolboxError::IntegrityMismatch {
                expected: expected.to_lowercase(),
                actual: actual_sha,
            });
        }

        let mime_type = req.mime_type.clone().filter(|m| !m.trim().is_empty()).unwrap_or(detected_mime);
        let ext = ext_from_mime(&mime_type);

        let local_rel_path = format!("originals/{}/{}/{}.{}", req.user_id, req.project_id, req.asset_id, ext);
        let thumb_rel_path = format!("thumbs/{}/{}/{}.png", req.user_id, req.project_id, req.asset_id);
        let final_path = base_dir.join(&local_rel_path);
        let thumb_path = base_dir.join(&thumb_rel_path);

        safe_parent(&base_dir, &final_path)?;
        safe_parent(&base_dir, &thumb_path)?;
        let tmp_clone = tmp_path.clone();
        let thumb_clone = thumb_path.clone();
        let final_clone = final_path.clone();
        let finalize_res = tokio::task::spawn_blocking(move || -> Result<()> {
            generate_thumbnail_320(&tmp_clone, &thumb_clone)?;
            move_file_safely(&tmp_clone, &final_clone)?;
            Ok(())
        })
        .await
        .map_err(|e| ToolboxError::Io(e.to_string()))?;

        if let Err(e) = finalize_res {
            let _ = tokio::fs::remove_file(&tmp_path).await;
            let _ = tokio::fs::remove_file(&thumb_path).await;
            return Err(e);
        }

        let guard = self.cache_dir.read().map_err(|_| ToolboxError::Io("cache lock".into()))?;
        if *guard != base_dir {
            return Err(ToolboxError::Io("cache moved during transfer".into()));
        }
        let now = Utc::now().timestamp();
        let record = CachedAssetRecord {
            asset_id: req.asset_id.clone(),
            user_id: req.user_id.clone(),
            project_id: req.project_id.clone(),
            sha256: actual_sha.clone(),
            local_rel_path: local_rel_path.clone(),
            thumb_rel_path: thumb_rel_path.clone(),
            file_size: file_size as i64,
            mime_type: mime_type.clone(),
            cloud_expires_at: req.cloud_expires_at,
            downloaded_at: now,
            last_accessed_at: now,
        };
        self.db.upsert_cached_asset(&record)?;

        Ok(build_cached_result(&base_dir, &record))
    }
}
mod download;
use download::{generate_thumbnail_320, move_file_safely};
