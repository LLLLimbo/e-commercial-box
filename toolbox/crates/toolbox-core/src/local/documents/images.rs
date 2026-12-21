use super::*;
use crate::project::Source;
use std::{
    fs,
    path::{Path, PathBuf},
};
use uuid::Uuid;

impl Account {
    fn image_dir(&self, draft: &str) -> Result<PathBuf> {
        let id = Uuid::parse_str(draft).map_err(|_| ToolboxError::InvalidInput("invalid draft".into()))?;
        let path = self.draft_root.join(id.to_string());
        if path.is_symlink()
            || self.draft_root.is_symlink()
            || self.draft_root.parent().is_some_and(Path::is_symlink)
        {
            return Err(ToolboxError::InvalidInput("invalid draft directory".into()));
        }
        Ok(path)
    }

    pub fn image_file(&self, draft: &str) -> Result<PathBuf> {
        let path = self.image_dir(draft)?;
        fs::create_dir_all(&path)?;
        Ok(path.join(format!("{}.png", Uuid::new_v4())))
    }

    /// Keep a private working copy independent of the original project's cache.
    pub fn copy_source(&self, draft: &str, source: &Source, original: &Path) -> Result<Source> {
        let mut local = Source::inspect(original).map_err(ToolboxError::InvalidInput)?;
        let ext = match local.mime.as_str() {
            "image/jpeg" => "jpg",
            "image/webp" => "webp",
            _ => "png",
        };
        let target = self.image_file(draft)?.with_extension(ext);
        fs::copy(original, &target)?;
        local.path = Some(target);
        local.reference = source.reference.clone();
        if !source.name.is_empty() {
            local.name = source.name.clone();
        }
        Ok(local)
    }

    // Never delete the seller's selected paths, including those referenced by stale documents.
    pub(super) fn clean_images(&self, draft: &str) {
        let Ok(path) = self.image_dir(draft) else { return };
        let Ok(files) = fs::read_dir(&path) else { return };
        for entry in files.flatten() {
            let image = entry.path();
            if matches!(image.extension().and_then(|s| s.to_str()), Some("png" | "webp" | "jpg"))
                && image.file_stem().and_then(|s| s.to_str()).is_some_and(|s| Uuid::parse_str(s).is_ok())
            {
                let _ = fs::remove_file(image);
            }
        }
        let _ = fs::remove_dir(path);
    }
}
