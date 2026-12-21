use super::*;
pub(super) fn sanitize_filename_token(raw: &str) -> String {
    let cleaned: String = raw
        .chars()
        .map(|c| if c.is_ascii_alphanumeric() || c == '-' || c == '_' { c } else { '_' })
        .collect();
    if cleaned.is_empty() { "image".to_string() } else { cleaned }
}

pub(super) fn build_sanitized_manifest(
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

pub(super) fn write_folder_export(
    target_dir: &Path,
    entries: &[ResolvedExportEntry],
    manifest: &str,
) -> Result<()> {
    if let Some(parent) = target_dir.parent() {
        std::fs::create_dir_all(parent)?;
    }
    std::fs::create_dir(target_dir)?;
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

pub(super) fn write_zip_export(
    zip_path: &Path,
    entries: &[ResolvedExportEntry],
    manifest: &str,
) -> Result<()> {
    if let Some(parent) = zip_path.parent()
        && !parent.as_os_str().is_empty()
    {
        std::fs::create_dir_all(parent)?;
    }
    let mut file = tempfile::NamedTempFile::new_in(zip_path.parent().unwrap_or_else(|| Path::new(".")))?;
    let mut zip = ZipWriter::new(file.as_file_mut());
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
    file.persist_noclobber(zip_path).map_err(|e| e.error)?;
    Ok(())
}
