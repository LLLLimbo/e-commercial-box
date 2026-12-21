use crate::{
    api::{Api, ApiError, Result},
    cache_manager::CacheManager,
    exporter::Exporter,
    models::{
        CacheResolveResult, ExportFormat, ExportImageItem, ExportProductInfo, ExportProjectRequest,
        ExportResult,
    },
    project::Project,
};
use chrono::{DateTime, Utc};
use std::{
    collections::HashSet,
    path::{Path, PathBuf},
    sync::Arc,
};

#[derive(Clone)]
pub struct Delivery {
    pub project: String,
    pub name: String,
    pub only: Option<String>,
    pub directory: PathBuf,
    pub format: ExportFormat,
    pub items: Vec<ExportImageItem>,
    pub missing: Vec<String>,
    pub versions: Vec<String>,
    pub info: ExportProductInfo,
    pub expires: i64,
}

impl Delivery {
    pub fn new(p: &Project, only: Option<&str>, cached: &HashSet<String>, now: DateTime<Utc>) -> Self {
        Self::plan(p, only, cached, p.writable(now))
    }

    pub fn cached(p: &Project, only: Option<&str>, cached: &HashSet<String>) -> Self {
        Self::plan(p, only, cached, false)
    }

    fn plan(p: &Project, only: Option<&str>, cached: &HashSet<String>, can_fetch: bool) -> Self {
        let mut items = p.export_items(only);
        let mut missing = Vec::new();
        let mut versions = Vec::new();
        for s in p.ordered().into_iter().filter(|s| only.is_none_or(|id| s.id == id)) {
            match s.active() {
                Some(a) if can_fetch || cached.contains(&a.id) => {
                    versions.push(format!("{:02} · V{}", s.order_index + 1, a.version_number))
                }
                _ => missing.push(s.label()),
            }
        }
        items.retain(|i| can_fetch || cached.contains(&i.asset_id));
        Self {
            project: p.id.clone(),
            name: p.name.clone(),
            only: only.map(str::to_string),
            format: ExportFormat::Folder,
            directory: dirs::download_dir().or_else(dirs::home_dir).unwrap_or_default(),
            items,
            missing,
            versions,
            info: p.export_info(),
            expires: if can_fetch { p.expires_at.timestamp() } else { 0 },
        }
    }

    pub fn target(&self) -> PathBuf {
        let clean: String =
            self.name.chars().filter(|c| !c.is_control() && !"<>:\"/\\|?*".contains(*c)).take(60).collect();
        let stem = clean.trim_matches([' ', '.']);
        let ext = if self.format == ExportFormat::Zip { ".zip" } else { "" };
        self.directory.join(format!("Ozon-{stem}{ext}"))
    }

    pub async fn export(
        mut self,
        api: Arc<Api>,
        user: &str,
        cache: Arc<CacheManager>,
    ) -> Result<ExportResult> {
        if self.items.is_empty() || !self.directory.is_absolute() {
            return Err(ApiError::Input("请选择可用的图片和导出目录".into()));
        }
        for item in &mut self.items {
            if let CacheResolveResult::Miss { .. } = cache.resolve_asset(user, &item.asset_id)? {
                if self.expires <= Utc::now().timestamp() {
                    return Err(ApiError::Input(format!("{} 的本机文件不存在，云端已过期", item.title)));
                }
                item.presigned_url = Some(api.download_url(&item.asset_id).await?);
            }
        }
        let target = unique_target(&self.target(), self.format)?;
        let req = ExportProjectRequest {
            user_id: user.into(),
            project_id: self.project,
            project_name: self.name,
            target_path: target.to_string_lossy().into_owned(),
            format: self.format,
            cloud_expires_at: self.expires,
            product_info: self.info,
            items: self.items,
        };
        Ok(Exporter::new(cache).export_project_images(req).await?)
    }
}

pub fn unique_target(path: &Path, format: ExportFormat) -> Result<PathBuf> {
    if !path.try_exists()? {
        return Ok(path.to_owned());
    }
    let (stem, ext) = match format {
        ExportFormat::Folder => (path.file_name(), ""),
        ExportFormat::Zip => (path.file_stem(), ".zip"),
    };
    let name = stem.ok_or(ApiError::InvalidData)?.to_string_lossy();
    for n in 2..=9999 {
        let other = path.with_file_name(format!("{name} ({n}){ext}"));
        if !other.try_exists()? {
            return Ok(other);
        }
    }
    Err(ApiError::Input("同名文件过多，请改用其他导出目录。".into()))
}
