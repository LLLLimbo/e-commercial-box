use super::*;
impl CacheManager {
    pub(super) async fn stream_download(&self, url: &str, tmp_path: &Path) -> Result<(String, String, u64)> {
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
            if total_bytes > 128 * 1024 * 1024 {
                return Err(ToolboxError::InvalidInput("asset too large".into()));
            }
            file.write_all(&bytes).await?;
        }
        file.flush().await?;

        Ok((content_type, hex::encode(hasher.finalize()), total_bytes))
    }
}

pub(super) fn generate_thumbnail_320(src_path: &Path, thumb_path: &Path) -> Result<()> {
    if let Some(parent) = thumb_path.parent() {
        std::fs::create_dir_all(parent)?;
    }
    let img = image::ImageReader::open(src_path)?.with_guessed_format()?.decode()?;
    let (w, h) = (img.width(), img.height());
    if w == 0 || h == 0 {
        return Err(ToolboxError::Image("zero-sized image".into()));
    }
    let target_h = ((h as f64) * (THUMBNAIL_WIDTH as f64) / (w as f64)).round().max(1.0) as u32;
    let thumb = if w <= THUMBNAIL_WIDTH {
        img
    } else {
        img.resize_exact(THUMBNAIL_WIDTH, target_h, FilterType::Triangle)
    };
    thumb.save_with_format(thumb_path, ImageFormat::Png)?;
    Ok(())
}

pub(super) fn move_file_safely(src: &Path, dst: &Path) -> Result<()> {
    if let Some(parent) = dst.parent() {
        std::fs::create_dir_all(parent)?;
    }
    if std::fs::rename(src, dst).is_err() {
        std::fs::copy(src, dst)?;
        std::fs::remove_file(src)?;
    }
    Ok(())
}
