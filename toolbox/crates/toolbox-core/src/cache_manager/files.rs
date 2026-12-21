use super::*;
pub(super) fn checked_file(base: &Path, rec: &CachedAssetRecord, thumb: bool) -> Result<PathBuf> {
    for segment in [&rec.user_id, &rec.project_id, &rec.asset_id] {
        validate_safe_segment(segment)?;
    }
    let (sub, rel, ext) = if thumb {
        ("thumbs", &rec.thumb_rel_path, "png")
    } else {
        ("originals", &rec.local_rel_path, ext_from_mime(&rec.mime_type))
    };
    let expected = format!("{sub}/{}/{}/{}.{}", rec.user_id, rec.project_id, rec.asset_id, ext);
    if rel != &expected {
        return Err(ToolboxError::InvalidInput("unexpected cache path".into()));
    }
    let path = base.join(rel);
    if path.exists() && path.canonicalize()? != base.canonicalize()?.join(rel) {
        return Err(ToolboxError::InvalidInput("cache path contains symbolic link".into()));
    }
    Ok(path)
}

impl CacheManager {
    pub fn resolve_asset(&self, user_id: &str, asset_id: &str) -> Result<CacheResolveResult> {
        let Some(rec) = self.db.get_cached_asset(user_id, asset_id)? else {
            return Ok(CacheResolveResult::Miss { asset_id: asset_id.to_string() });
        };

        let base_dir = self.current_cache_dir()?;
        let abs_path = checked_file(&base_dir, &rec, false)?;
        if !abs_path.is_file() {
            let _ = self.db.delete_cached_asset(user_id, asset_id);
            return Ok(CacheResolveResult::Miss { asset_id: asset_id.to_string() });
        }

        let _ = self.db.touch_cached_asset(user_id, asset_id, Utc::now().timestamp());
        Ok(CacheResolveResult::Hit { asset: Box::new(build_cached_result(&base_dir, &rec)) })
    }

    pub fn resolve_protocol_file(&self, parsed: &ParsedAssetUri) -> Result<Option<(PathBuf, String)>> {
        let Some(rec) = self.db.get_cached_asset(&parsed.user_id, &parsed.asset_id)? else {
            return Ok(None);
        };
        let base_dir = self.current_cache_dir()?;
        let thumb = parsed.kind == AssetRequestKind::Thumbnail;
        let target = checked_file(&base_dir, &rec, thumb)?;
        let mime = if thumb { "image/png".into() } else { rec.mime_type };
        Ok(target.is_file().then_some((target, mime)))
    }

    pub fn valid_assets(&self, user: &str) -> Result<Vec<CachedAssetRecord>> {
        let base = self.current_cache_dir()?;
        Ok(self
            .db
            .list_cached_assets(user)?
            .into_iter()
            .filter(|r| checked_file(&base, r, false).is_ok_and(|p| p.is_file()))
            .collect())
    }
}
pub(super) fn build_cached_result(base_dir: &Path, rec: &CachedAssetRecord) -> CachedAssetResult {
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

pub(super) fn ext_from_mime(mime: &str) -> &'static str {
    match mime.to_ascii_lowercase().as_str() {
        "image/jpeg" | "image/jpg" => "jpg",
        "image/webp" => "webp",
        _ => "png",
    }
}

use std::fs;
pub(super) fn safe_parent(base: &Path, target: &Path) -> Result<()> {
    let parent = target.parent().ok_or_else(|| ToolboxError::InvalidInput("invalid cache path".into()))?;
    let rel = parent.strip_prefix(base).map_err(|e| ToolboxError::InvalidInput(e.to_string()))?;
    let mut current = base.to_owned();
    for part in rel.components() {
        if !matches!(part, std::path::Component::Normal(_)) {
            return Err(ToolboxError::InvalidInput("invalid directory".into()));
        }
        current.push(part);
        if !current.exists() {
            fs::create_dir_all(&current)?;
        }
        if current.symlink_metadata()?.is_symlink() {
            return Err(ToolboxError::InvalidInput("unsafe cache directory".into()));
        }
    }
    if target.symlink_metadata().is_ok_and(|m| m.is_symlink()) {
        return Err(ToolboxError::InvalidInput("unsafe cache file".into()));
    }
    Ok(())
}
