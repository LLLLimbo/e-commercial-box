use super::{Draft, FILE_LIMIT, Source, TOTAL_LIMIT};
use image::{ImageFormat, ImageReader};
use std::path::{Path, PathBuf};

impl Source {
    pub fn inspect(path: &Path) -> Result<Self, String> {
        let name = path.file_name().unwrap_or_default().to_string_lossy().to_string();
        let meta = path.metadata().map_err(|_| "找不到文件，请重新定位")?;
        if !meta.is_file() || meta.len() == 0 {
            return Err("请选择非空图片文件".into());
        }
        if meta.len() > FILE_LIMIT {
            return Err("单张图片不能超过 20 MB".into());
        }
        let reader =
            ImageReader::open(path).and_then(|f| f.with_guessed_format()).map_err(|_| "无法读取文件")?;
        let mime = match reader.format() {
            Some(ImageFormat::Jpeg) => "image/jpeg",
            Some(ImageFormat::Png) => "image/png",
            Some(ImageFormat::WebP) => "image/webp",
            _ => return Err("仅支持 PNG、JPEG 和 WebP".into()),
        };
        let (w, h) = reader.into_dimensions().map_err(|_| "图片损坏，请重新选择")?;
        if w == 0 || h == 0 {
            return Err("图片没有有效尺寸".into());
        }
        Ok(Self {
            name,
            path: Some(path.to_path_buf()),
            bytes: meta.len(),
            mime: mime.into(),
            ..Default::default()
        })
    }
}

impl Draft {
    pub fn import(&mut self, paths: Vec<PathBuf>) -> Vec<String> {
        let mut errors = Vec::new();
        let mut used: u64 = self.sources.iter().map(|s| s.bytes).sum();
        for path in paths {
            let name = path.file_name().unwrap_or_default().to_string_lossy();
            match Source::inspect(&path) {
                Err(e) => errors.push(format!("{name} · {e}")),
                Ok(s) if used + s.bytes > TOTAL_LIMIT => {
                    errors.push(format!("{name} · 这件商品的图片总量不能超过 300 MB"))
                }
                Ok(s) => {
                    used += s.bytes;
                    self.sources.push(s)
                }
            }
        }
        errors
    }

    pub fn relocate(&mut self, index: usize, path: &Path) -> Result<(), String> {
        let mut source = Source::inspect(path)?;
        let old = self.sources.get(index).ok_or("找不到这张图片")?;
        let used: u64 = self.sources.iter().map(|s| s.bytes).sum();
        if used - old.bytes + source.bytes > TOTAL_LIMIT {
            return Err("图片总量不能超过 300 MB".into());
        }
        if old.uploaded() {
            return Err("已上传的图片请在新草稿中替换".into());
        }
        source.reference = old.reference.clone();
        self.sources[index] = source;
        Ok(())
    }
}
