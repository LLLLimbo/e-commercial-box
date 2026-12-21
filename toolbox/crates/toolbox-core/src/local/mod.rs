mod documents;
mod settings;
pub use documents::*;
pub use settings::*;

use crate::{
    auth_store::AuthStore,
    cache_manager::CacheManager,
    db::Database,
    error::{Result, ToolboxError},
};
use rusqlite::DatabaseName;
use std::{path::Path, sync::Arc};

pub const IDENTIFIER: &str = "com.xiongzhanggui.ozontoolbox";

#[derive(Clone)]
pub struct Storage {
    pub db: Arc<Database>,
    pub auth: Arc<AuthStore>,
    pub cache: Arc<CacheManager>,
    pub data_dir: std::path::PathBuf,
}

impl Storage {
    pub fn desktop() -> Result<Self> {
        #[cfg(debug_assertions)]
        if let Some(root) = std::env::var_os("TOOLBOX_DEV_DATA") {
            let path = Path::new(&root);
            use crate::auth_store::EncryptedSqliteBackend;
            let mut isolated = Self::open(path, &path.join("ozon-assets"))?;
            let db = isolated.db.clone();
            let key = EncryptedSqliteBackend::derive_device_key(&path.to_string_lossy());
            let backend = Arc::new(EncryptedSqliteBackend::new(db.clone(), key));
            isolated.auth = Arc::new(AuthStore::with_backend(db, backend));
            return Ok(isolated);
        }
        let data = dirs::data_dir().ok_or_else(|| ToolboxError::Io("missing data directory".into()))?;
        let cache = dirs::cache_dir().ok_or_else(|| ToolboxError::Io("missing cache directory".into()))?;
        Self::open(&data.join(IDENTIFIER), &cache.join(IDENTIFIER).join("ozon-assets"))
    }

    pub fn open(data: &Path, cache: &Path) -> Result<Self> {
        let db_path = data.join("toolbox.db");
        let existing = db_path.is_file();
        let db = Arc::new(Database::open(&db_path)?);
        if db.schema_version()? < 2 {
            migrate(&db, existing, data)?;
        }
        let auth = Arc::new(AuthStore::new(db.clone(), &data.to_string_lossy()));
        let cache = Arc::new(CacheManager::new(db.clone(), cache.to_owned())?);
        Ok(Self { db, auth, cache, data_dir: data.to_owned() })
    }

    pub fn account(&self, id: &str) -> Result<Account> {
        if id.is_empty() || !id.chars().all(|c| c.is_ascii_alphanumeric() || c == '-' || c == '_') {
            return Err(ToolboxError::InvalidInput("invalid account".into()));
        }
        Ok(Account {
            db: self.db.clone(),
            user: id.into(),
            draft_root: self.data_dir.join("draft-images").join(id),
        })
    }
}

fn migrate(db: &Database, existing: bool, data: &Path) -> Result<()> {
    let mut conn = db.lock_conn()?;
    if existing {
        let backup = data.join("toolbox.pre-gpui.db");
        if !backup.exists() {
            let pending = tempfile::NamedTempFile::new_in(data)?.into_temp_path();
            conn.backup(DatabaseName::Main, &pending, None)?;
            pending.persist_noclobber(backup).map_err(|e| ToolboxError::Io(e.to_string()))?;
        }
    }
    let tx = conn.transaction()?;
    tx.execute_batch(
        "CREATE TABLE IF NOT EXISTS native_documents (
      user_id TEXT NOT NULL, kind TEXT NOT NULL, id TEXT NOT NULL, project_id TEXT,
      payload TEXT NOT NULL, updated INTEGER NOT NULL,
      PRIMARY KEY(user_id, kind, id)
    );
    CREATE INDEX IF NOT EXISTS native_by_project ON native_documents(user_id, project_id);
    INSERT OR IGNORE INTO schema_migrations(version,applied_at) VALUES(2,unixepoch());",
    )?;
    tx.commit()?;
    Ok(())
}
