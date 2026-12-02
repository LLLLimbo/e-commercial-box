use crate::cache_manager::CacheManager;
use crate::error::{Result, ToolboxError};
use crate::models::{
    CacheResolveResult, CacheStoreRequest, ExportFormat, ExportImageItem, ExportImageKind,
    ExportProjectRequest, ExportResult,
};
use chrono::Utc;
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
            return Err(ToolboxError::InvalidInput(
                "user_id and project_id are required".into(),
            ));
        }
        if req.target_path.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("target_path is required".into()));
        }

        let mut fetched_from_cloud_count = 0usize;
        let mut hero_count = 0usize;
        let mut detail_count = 0usize;
        let mut entries = Vec::with_capacity(req.items.len());
        let now = Utc::now().timestamp();

        for item in &req.items {
            let (source_file, fetched) = self
                .resolve_or_fetch(&req.user_id, &req.project_id, req.cloud_expires_at, now, item)
                .await?;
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
            let ext = source_file
                .extension()
                .and_then(|s| s.to_str())
                .unwrap_or("png");
            let safe_role = sanitize_filename_token(&item.image_role);
            let archive_path = format!("{folder}/{:02}-{safe_role}.{ext}", item.order_index);
            entries.push(ResolvedExportEntry {
                archive_path,
                source_file,
                item: item.clone(),
            });
        }

        let manifest_content = build_sanitized_manifest(&req, &entries);
        let target = PathBuf::from(&req.target_path);

        match req.format {
            ExportFormat::Folder => {
                write_folder_export(&target, &entries, &manifest_content)?;
            }
            ExportFormat::Zip => {
                write_zip_export(&target, &entries, &manifest_content)?;
            }
        }

        Ok(ExportResult {
            output_path: req.target_path,
            exported_count: entries.len(),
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

fn sanitize_filename_token(raw: &str) -> String {
    let cleaned: String = raw
        .chars()
        .map(|c| {
            if c.is_ascii_alphanumeric() || c == '-' || c == '_' {
                c
            } else {
                '_'
            }
        })
        .collect();
    if cleaned.is_empty() {
        "image".to_string()
    } else {
        cleaned
    }
}

fn build_sanitized_manifest(
    req: &ExportProjectRequest,
    entries: &[ResolvedExportEntry],
) -> String {
    let mut lines = Vec::new();
    lines.push("熊掌柜Ozon工具箱 — 导出商品资料与 3:4 尺寸说明".to_string());
    lines.push("================================================".to_string());
    lines.push(format!("作品名称: {}", req.project_name));
    lines.push("目标平台: Ozon".to_string());
    lines.push("画面语言: 纯俄语 (ru-RU)".to_string());
    lines.push("标准规格: 3:4 竖版 · 标准画质".to_string());
    lines.push("说明: 3:4 为 Ozon 商品卡与详情图标准竖版比例，导出文件均按独立图片保存。".to_string());
    lines.push(String::new());
    lines.push("[脱敏商品资料]".to_string());
    lines.push(format!("商品标题: {}", req.product_info.title));
    if !req.product_info.specifications.trim().is_empty() {
        lines.push(format!("规格参数: {}", req.product_info.specifications));
    }
    if let Some(qty) = &req.product_info.sale_quantity {
        lines.push(format!("售卖数量: {qty}"));
    }
    if let Some(comp) = &req.product_info.composition_summary {
        lines.push(format!("套装/组成: {comp}"));
    }
    lines.push(String::new());
    lines.push("[导出图片清单]".to_string());
    for entry in entries {
        let dims = match (entry.item.width, entry.item.height) {
            (Some(w), Some(h)) => format!("{w}x{h}"),
            _ => "未知尺寸".to_string(),
        };
        let ratio_note = match entry.item.ratio_valid {
            Some(true) => "3:4 比例正常",
            Some(false) => "比例需人工核对",
            None => "未校验比例",
        };
        lines.push(format!(
            "- {} | 角色: {} | 标题: {} | 尺寸: {} ({})",
            entry.archive_path, entry.item.image_role, entry.item.title, dims, ratio_note
        ));
    }
    lines.join("\n")
}

fn write_folder_export(
    target_dir: &Path,
    entries: &[ResolvedExportEntry],
    manifest: &str,
) -> Result<()> {
    std::fs::create_dir_all(target_dir.join(HERO_DIR))?;
    std::fs::create_dir_all(target_dir.join(DETAIL_DIR))?;

    for entry in entries {
        let dst = target_dir.join(&entry.archive_path);
        if let Some(parent) = dst.parent() {
            std::fs::create_dir_all(parent)?;
        }
        std::fs::copy(&entry.source_file, &dst)?;
    }

    std::fs::write(target_dir.join(MANIFEST_NAME), manifest.as_bytes())?;
    Ok(())
}

fn write_zip_export(
    zip_path: &Path,
    entries: &[ResolvedExportEntry],
    manifest: &str,
) -> Result<()> {
    if let Some(parent) = zip_path.parent() {
        if !parent.as_os_str().is_empty() {
            std::fs::create_dir_all(parent)?;
        }
    }
    let file = File::create(zip_path)?;
    let mut zip = ZipWriter::new(file);
    let options = SimpleFileOptions::default().compression_method(CompressionMethod::Deflated);

    zip.add_directory(format!("{HERO_DIR}/"), options)?;
    zip.add_directory(format!("{DETAIL_DIR}/"), options)?;

    for entry in entries {
        zip.start_file(&entry.archive_path, options)?;
        let mut src = File::open(&entry.source_file)?;
        std::io::copy(&mut src, &mut zip)?;
    }

    zip.start_file(MANIFEST_NAME, options)?;
    zip.write_all(manifest.as_bytes())?;
    zip.finish()?;
    Ok(())
}
