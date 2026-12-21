mod output;
use crate::cache_manager::CacheManager;
use crate::error::{Result, ToolboxError};
use crate::models::{
    CacheResolveResult, CacheStoreRequest, ExportFormat, ExportImageItem, ExportImageKind,
    ExportProjectRequest, ExportResult,
};
use chrono::Utc;
use output::{build_sanitized_manifest, sanitize_filename_token, write_folder_export, write_zip_export};
use std::fs::File;
use std::io::Write;
use std::path::{Path, PathBuf};
use std::sync::Arc;
use zip::write::SimpleFileOptions;
use zip::{CompressionMethod, ZipWriter};

const HERO_DIR: &str = "00-商品卡图片";
const DETAIL_DIR: &str = "01-富文本详情图";
const MANIFEST_NAME: &str = "商品资料与尺寸说明.txt";

pub struct Exporter {
    cache: Arc<CacheManager>,
}

struct ResolvedExportEntry {
    archive_path: String,
    source_file: PathBuf,
    item: ExportImageItem,
}

impl Exporter {
    pub fn new(cache: Arc<CacheManager>) -> Self {
        Self { cache }
    }

    pub async fn export_project_images(&self, req: ExportProjectRequest) -> Result<ExportResult> {
        if req.user_id.trim().is_empty() || req.project_id.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("user_id and project_id are required".into()));
        }
        if req.target_path.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("target_path is required".into()));
        }

        let target = PathBuf::from(&req.target_path);
        if target.try_exists()? {
            return Err(ToolboxError::InvalidInput("export destination already exists".into()));
        }
        let mut fetched_from_cloud_count = 0usize;
        let mut hero_count = 0usize;
        let mut detail_count = 0usize;
        let mut entries = Vec::with_capacity(req.items.len());
        let now = Utc::now().timestamp();

        for item in &req.items {
            let (source_file, fetched) =
                self.resolve_or_fetch(&req.user_id, &req.project_id, req.cloud_expires_at, now, item).await?;
            if fetched {
                fetched_from_cloud_count += 1;
            }
            let folder = match item.kind {
                ExportImageKind::Hero => {
                    hero_count += 1;
                    HERO_DIR
                }
                ExportImageKind::Detail => {
                    detail_count += 1;
                    DETAIL_DIR
                }
            };
            let ext = source_file.extension().and_then(|s| s.to_str()).unwrap_or("png");
            let safe_role = sanitize_filename_token(&item.image_role);
            let archive_path = format!("{folder}/{:02}-{safe_role}.{ext}", item.order_index);
            entries.push(ResolvedExportEntry { archive_path, source_file, item: item.clone() });
        }

        let manifest_content = build_sanitized_manifest(&req, &entries);
        let exported_count = entries.len();
        tokio::task::spawn_blocking(move || match req.format {
            ExportFormat::Folder => write_folder_export(&target, &entries, &manifest_content),
            ExportFormat::Zip => write_zip_export(&target, &entries, &manifest_content),
        })
        .await
        .map_err(|e| ToolboxError::Io(e.to_string()))??;

        Ok(ExportResult {
            output_path: req.target_path,
            exported_count,
            hero_count,
            detail_count,
            fetched_from_cloud_count,
            manifest_file: MANIFEST_NAME.to_string(),
        })
    }

    async fn resolve_or_fetch(
        &self,
        user_id: &str,
        project_id: &str,
        cloud_expires_at: i64,
        now: i64,
        item: &ExportImageItem,
    ) -> Result<(PathBuf, bool)> {
        if let CacheResolveResult::Hit { asset } = self.cache.resolve_asset(user_id, &item.asset_id)? {
            return Ok((PathBuf::from(asset.local_abs_path), false));
        }

        if now >= cloud_expires_at {
            return Err(ToolboxError::AssetExpiredFromCloud(item.asset_id.clone()));
        }

        let Some(url) = &item.presigned_url else {
            return Err(ToolboxError::NotFound(format!(
                "asset {} missing locally and no presigned url provided",
                item.asset_id
            )));
        };

        let stored = self
            .cache
            .store_from_url(CacheStoreRequest {
                user_id: user_id.to_string(),
                project_id: project_id.to_string(),
                asset_id: item.asset_id.clone(),
                url: url.clone(),
                expected_sha256: item.expected_sha256.clone(),
                mime_type: item.mime_type.clone(),
                cloud_expires_at,
            })
            .await?;
        Ok((PathBuf::from(stored.local_abs_path), true))
    }
}
