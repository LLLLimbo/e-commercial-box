use crate::db::Database;
use crate::error::{Result, ToolboxError};
use crate::models::{
    CacheChangeDirResult, CacheCleanupMode, CacheCleanupResult, CacheResolveResult, CacheStats,
    CacheStoreRequest, CachedAssetRecord, CachedAssetResult,
};
use chrono::Utc;
use futures_util::StreamExt;
use image::imageops::FilterType;
use image::ImageFormat;
use sha2::{Digest, Sha256};
use std::path::{Path, PathBuf};
use std::sync::{Arc, RwLock};
use tokio::io::AsyncWriteExt;
use uuid::Uuid;

const SETTING_CACHE_DIR: &str = "cache_dir";
const THUMBNAIL_WIDTH: u32 = 320;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AssetRequestKind {
    Original,
    Thumbnail,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ParsedAssetUri {
    pub user_id: String,
    pub asset_id: String,
    pub kind: AssetRequestKind,
}

pub fn parse_ozon_asset_uri(uri: &str) -> Result<ParsedAssetUri> {
    let without_scheme = uri
        .strip_prefix("ozonasset://")
        .ok_or_else(|| ToolboxError::InvalidInput("invalid ozonasset scheme".into()))?;
    let (path_part, query_part) = match without_scheme.split_once('?') {
        Some((p, q)) => (p, Some(q)),
        None => (without_scheme, None),
    };
    let mut parts = path_part.split('/').filter(|s| !s.is_empty());
    let _host = parts
        .next()
        .ok_or_else(|| ToolboxError::InvalidInput("missing uri host".into()))?;
    let user_id = parts
        .next()
        .ok_or_else(|| ToolboxError::InvalidInput("missing user_id segment".into()))?;
    let asset_id = parts
        .next()
        .ok_or_else(|| ToolboxError::InvalidInput("missing asset_id segment".into()))?;
    if parts.next().is_some() {
        return Err(ToolboxError::InvalidInput("unexpected extra path segment".into()));
    }

    validate_safe_segment(user_id)?;
    validate_safe_segment(asset_id)?;

    let kind = match query_part {
        Some(q) if q.split('&').any(|kv| kv == "thumb=1" || kv == "thumb=true") => {
            AssetRequestKind::Thumbnail
        }
        _ => AssetRequestKind::Original,
    };

    Ok(ParsedAssetUri {
        user_id: user_id.to_string(),
        asset_id: asset_id.to_string(),
        kind,
    })
}

fn validate_safe_segment(seg: &str) -> Result<()> {
    if seg.is_empty()
        || seg == "."
        || seg == ".."
        || seg.contains("..")
        || seg.contains('/')
        || seg.contains('\\')
        || seg.contains('\0')
    {
        return Err(ToolboxError::InvalidInput(
            "unsafe path segment in asset uri".into(),
        ));
    }
    Ok(())
}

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
        let http = reqwest::Client::builder()
            .timeout(std::time::Duration::from_secs(120))
            .build()?;

        Ok(Self {
            db,
            cache_dir: RwLock::new(active_dir),
            http,
        })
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
            return Err(ToolboxError::InvalidInput(
                "asset download url must be http or https".into(),
            ));
        }

        let base_dir = self.current_cache_dir()?;
        Self::ensure_cache_subdirs(&base_dir)?;

        let tmp_path = base_dir.join("tmp").join(format!("{}.part", Uuid::new_v4()));
        let download_res = self.stream_download(&req.url, &tmp_path).await;
        let (detected_mime, actual_sha, file_size) = match download_res {
            Ok(info) => info,
            Err(e) => {
                let _ = tokio::fs::remove_file(&tmp_path).await;
                return Err(e);
            }
        };

        if let Some(expected) = &req.expected_sha256 {
            if !expected.eq_ignore_ascii_case(&actual_sha) {
                let _ = tokio::fs::remove_file(&tmp_path).await;
                return Err(ToolboxError::IntegrityMismatch {
                    expected: expected.to_lowercase(),
                    actual: actual_sha,
                });
            }
        }

        let mime_type = req
            .mime_type
            .clone()
            .filter(|m| !m.trim().is_empty())
            .unwrap_or(detected_mime);
        let ext = ext_from_mime(&mime_type);

        let local_rel_path = format!("originals/{}/{}/{}.{}", req.user_id, req.project_id, req.asset_id, ext);
        let thumb_rel_path = format!("thumbs/{}/{}/{}.png", req.user_id, req.project_id, req.asset_id);
        let final_path = base_dir.join(&local_rel_path);
        let thumb_path = base_dir.join(&thumb_rel_path);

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

    async fn stream_download(&self, url: &str, tmp_path: &Path) -> Result<(String, String, u64)> {
        let resp = self.http.get(url).send().await?.error_for_status()?;
        let content_type = resp
            .headers()
            .get(reqwest::header::CONTENT_TYPE)
            .and_then(|v| v.to_str().ok())
            .map(|s| s.split(';').next().unwrap_or(s).trim().to_string())
            .unwrap_or_else(|| "image/png".to_string());

        let mut file = tokio::fs::File::create(tmp_path).await?;
        let mut hasher = Sha256::new();
        let mut total_bytes: u64 = 0;
        let mut stream = resp.bytes_stream();

        while let Some(chunk) = stream.next().await {
            let bytes = chunk?;
            hasher.update(&bytes);
            total_bytes += bytes.len() as u64;
            file.write_all(&bytes).await?;
        }
        file.flush().await?;

        Ok((content_type, hex::encode(hasher.finalize()), total_bytes))
    }

    pub fn resolve_asset(&self, user_id: &str, asset_id: &str) -> Result<CacheResolveResult> {
        let Some(rec) = self.db.get_cached_asset(user_id, asset_id)? else {
            return Ok(CacheResolveResult::Miss {
                asset_id: asset_id.to_string(),
            });
        };

        let base_dir = self.current_cache_dir()?;
        let abs_path = base_dir.join(&rec.local_rel_path);
        if !abs_path.is_file() {
            let _ = self.db.delete_cached_asset(user_id, asset_id);
            return Ok(CacheResolveResult::Miss {
                asset_id: asset_id.to_string(),
            });
        }

        let _ = self
            .db
            .touch_cached_asset(user_id, asset_id, Utc::now().timestamp());
        Ok(CacheResolveResult::Hit {
            asset: Box::new(build_cached_result(&base_dir, &rec)),
        })
    }

    pub fn resolve_protocol_file(&self, parsed: &ParsedAssetUri) -> Result<Option<(PathBuf, String)>> {
        let Some(rec) = self.db.get_cached_asset(&parsed.user_id, &parsed.asset_id)? else {
            return Ok(None);
        };
        let base_dir = self.current_cache_dir()?;
        let (rel, mime) = match parsed.kind {
            AssetRequestKind::Original => (&rec.local_rel_path, rec.mime_type),
            AssetRequestKind::Thumbnail => (&rec.thumb_rel_path, "image/png".to_string()),
        };
        let target = base_dir.join(rel);
        if !target.is_file() {
            return Ok(None);
        }
        let canon_base = std::fs::canonicalize(&base_dir)?;
        let canon_target = std::fs::canonicalize(&target)?;
        if !canon_target.starts_with(&canon_base) {
            return Err(ToolboxError::InvalidInput("path traversal blocked".into()));
        }
        Ok(Some((canon_target, mime)))
    }

    pub fn get_stats(&self, user_id: &str, now_override: Option<i64>) -> Result<CacheStats> {
        let now = now_override.unwrap_or_else(|| Utc::now().timestamp());
        let assets = self.db.list_cached_assets(user_id)?;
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

    pub fn change_dir(&self, new_dir_str: &str) -> Result<CacheChangeDirResult> {
        let trimmed = new_dir_str.trim();
        if trimmed.is_empty() {
            return Err(ToolboxError::InvalidInput("new cache_dir cannot be empty".into()));
        }
        let new_dir = PathBuf::from(trimmed);
        let old_dir = self.current_cache_dir()?;
        if new_dir == old_dir {
            return Err(ToolboxError::InvalidInput("new cache_dir is identical to current".into()));
        }
        if new_dir.starts_with(&old_dir) || old_dir.starts_with(&new_dir) {
            return Err(ToolboxError::InvalidInput(
                "new cache_dir cannot overlap with current cache_dir".into(),
            ));
        }

        Self::ensure_cache_subdirs(&new_dir)?;
        let mut migrated_files = 0usize;
        let mut migrated_bytes = 0u64;

        for sub in ["originals", "thumbs"] {
            let src_sub = old_dir.join(sub);
            let dst_sub = new_dir.join(sub);
            if src_sub.exists() {
                let (files, bytes) = migrate_tree_preserving_rel(&src_sub, &dst_sub)?;
                migrated_files += files;
                migrated_bytes += bytes;
            }
        }

        self.db.set_setting(SETTING_CACHE_DIR, trimmed, None)?;
        let mut guard = self
            .cache_dir
            .write()
            .map_err(|_| ToolboxError::Io("cache_dir lock poisoned".into()))?;
        *guard = new_dir;

        Ok(CacheChangeDirResult {
            new_dir: trimmed.to_string(),
            migrated_files,
            migrated_bytes,
        })
    }

    pub fn cleanup(
        &self,
        user_id: &str,
        mode: CacheCleanupMode,
        now_override: Option<i64>,
    ) -> Result<CacheCleanupResult> {
        let now = now_override.unwrap_or_else(|| Utc::now().timestamp());
        let base_dir = self.current_cache_dir()?;
        let assets = self.db.list_cached_assets(user_id)?;

        let mut freed_bytes = 0u64;
        let mut deleted_count = 0usize;

        for asset in assets {
            let should_delete = match mode {
                CacheCleanupMode::Redownloadable7d => asset.cloud_expires_at > now,
                CacheCleanupMode::All => true,
            };
            if !should_delete {
                continue;
            }

            remove_file_if_exists(&base_dir.join(&asset.local_rel_path))?;
            remove_file_if_exists(&base_dir.join(&asset.thumb_rel_path))?;
            self.db.delete_cached_asset(user_id, &asset.asset_id)?;

            freed_bytes += asset.file_size.max(0) as u64;
            deleted_count += 1;
        }

        Ok(CacheCleanupResult {
            freed_bytes,
            deleted_count,
        })
    }
}

fn build_cached_result(base_dir: &Path, rec: &CachedAssetRecord) -> CachedAssetResult {
    let local_abs = base_dir.join(&rec.local_rel_path);
    let thumb_abs = base_dir.join(&rec.thumb_rel_path);
    CachedAssetResult {
        asset_id: rec.asset_id.clone(),
        user_id: rec.user_id.clone(),
        project_id: rec.project_id.clone(),
        sha256: rec.sha256.clone(),
        local_rel_path: rec.local_rel_path.clone(),
        thumb_rel_path: rec.thumb_rel_path.clone(),
        local_abs_path: local_abs.to_string_lossy().to_string(),
        thumb_abs_path: thumb_abs.to_string_lossy().to_string(),
        asset_url: format!("ozonasset://localhost/{}/{}", rec.user_id, rec.asset_id),
        thumb_url: format!("ozonasset://localhost/{}/{}?thumb=1", rec.user_id, rec.asset_id),
        file_size: rec.file_size,
        mime_type: rec.mime_type.clone(),
        cloud_expires_at: rec.cloud_expires_at,
    }
}

fn ext_from_mime(mime: &str) -> &'static str {
    match mime.to_ascii_lowercase().as_str() {
        "image/jpeg" | "image/jpg" => "jpg",
        "image/webp" => "webp",
        _ => "png",
    }
}

fn generate_thumbnail_320(src_path: &Path, thumb_path: &Path) -> Result<()> {
    if let Some(parent) = thumb_path.parent() {
        std::fs::create_dir_all(parent)?;
    }
    let img = image::ImageReader::open(src_path)?
        .with_guessed_format()?
        .decode()?;
    let (w, h) = (img.width(), img.height());
    if w == 0 || h == 0 {
        return Err(ToolboxError::Image("zero-sized image".into()));
    }
    let target_h = ((h as f64) * (THUMBNAIL_WIDTH as f64) / (w as f64))
        .round()
        .max(1.0) as u32;
    let thumb = if w <= THUMBNAIL_WIDTH {
        img
    } else {
        img.resize_exact(THUMBNAIL_WIDTH, target_h, FilterType::Triangle)
    };
    thumb.save_with_format(thumb_path, ImageFormat::Png)?;
    Ok(())
}

fn move_file_safely(src: &Path, dst: &Path) -> Result<()> {
    if let Some(parent) = dst.parent() {
        std::fs::create_dir_all(parent)?;
    }
    if std::fs::rename(src, dst).is_err() {
        std::fs::copy(src, dst)?;
        std::fs::remove_file(src)?;
    }
    Ok(())
}

fn migrate_tree_preserving_rel(src_root: &Path, dst_root: &Path) -> Result<(usize, u64)> {
    let mut files = 0usize;
    let mut bytes = 0u64;
    let mut stack = vec![src_root.to_path_buf()];

    while let Some(dir) = stack.pop() {
        for entry in std::fs::read_dir(&dir)? {
            let entry = entry?;
            let path = entry.path();
            if path.is_dir() {
                stack.push(path);
                continue;
            }
            let rel = path
                .strip_prefix(src_root)
                .map_err(|e| ToolboxError::Io(e.to_string()))?;
            let target = dst_root.join(rel);
            if let Some(parent) = target.parent() {
                std::fs::create_dir_all(parent)?;
            }
            let len = std::fs::copy(&path, &target)?;
            let copied_len = std::fs::metadata(&target)?.len();
            if len != copied_len {
                return Err(ToolboxError::Io("migrated file size mismatch".into()));
            }
            std::fs::remove_file(&path)?;
            files += 1;
            bytes += len;
        }
    }
    Ok((files, bytes))
}

fn remove_file_if_exists(path: &Path) -> Result<()> {
    match std::fs::remove_file(path) {
        Ok(()) => Ok(()),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(()),
        Err(e) => Err(ToolboxError::Io(e.to_string())),
    }
}
