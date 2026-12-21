use super::files::checked_file;
use super::*;
use std::fs::{self, File};
fn digest(file: &Path) -> Result<Vec<u8>> {
    let mut sha = Sha256::new();
    std::io::copy(&mut File::open(file)?, &mut sha)?;
    Ok(sha.finalize().to_vec())
}

fn copy_checked(src: &Path, dst: &Path) -> Result<u64> {
    if !dst.exists() {
        let mut tmp = tempfile::NamedTempFile::new_in(dst.parent().unwrap())?;
        std::io::copy(&mut File::open(src)?, &mut tmp)?;
        tmp.as_file().sync_all()?;
        tmp.persist_noclobber(dst).map_err(|e| e.error)?;
    }
    if digest(src)? != digest(dst)? {
        return Err(ToolboxError::Io("cache migration conflict".into()));
    }
    Ok(src.metadata()?.len())
}

impl CacheManager {
    pub fn change_dir(&self, new_dir_str: &str) -> Result<CacheChangeDirResult> {
        let new_dir = PathBuf::from(new_dir_str.trim());
        if !new_dir.is_absolute() {
            return Err(ToolboxError::InvalidInput("absolute cache path required".into()));
        }
        let mut guard = self.cache_dir.write().map_err(|_| ToolboxError::Io("cache lock".into()))?;
        let old = guard.canonicalize()?;
        fs::create_dir_all(&new_dir)?;
        let new = new_dir.canonicalize()?;
        if new.starts_with(&old) || old.starts_with(&new) {
            return Err(ToolboxError::InvalidInput("overlapping cache directories".into()));
        }
        Self::ensure_cache_subdirs(&new)?;
        let users = {
            let db = self.db.lock_conn()?;
            let mut stmt = db.prepare("SELECT DISTINCT user_id FROM cached_assets")?;
            stmt.query_map([], |row| row.get::<_, String>(0))?.collect::<std::result::Result<Vec<_>, _>>()?
        };
        let mut moved = Vec::new();
        let mut migrated_bytes = 0;
        for user in users {
            for record in self.db.list_cached_assets(&user)? {
                for thumb in [false, true] {
                    let src = checked_file(&old, &record, thumb)?;
                    if !src.is_file() {
                        continue;
                    }
                    let dst = checked_file(&new, &record, thumb)?;
                    safe_parent(&new, &dst)?;
                    migrated_bytes += copy_checked(&src, &dst)?;
                    moved.push(src);
                }
            }
        }
        self.db.set_setting(SETTING_CACHE_DIR, new_dir_str.trim(), None)?;
        *guard = new_dir;
        // Keep originals in place until every copy has been verified and SQLite has committed.
        for old in &moved {
            let _ = fs::remove_file(old);
        }
        Ok(CacheChangeDirResult {
            new_dir: new_dir_str.trim().into(),
            migrated_files: moved.len(),
            migrated_bytes,
        })
    }
}
