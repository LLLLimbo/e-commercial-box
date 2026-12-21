mod backends;
mod encrypted;
use crate::db::Database;
use crate::error::{Result, ToolboxError};
use crate::models::AuthTokensPayload;
use aes_gcm::aead::{Aead, KeyInit};
use aes_gcm::{Aes256Gcm, Nonce};
pub use backends::{InMemorySecretBackend, OsKeyringBackend, SecretBackend};
use base64::Engine;
use base64::engine::general_purpose::STANDARD as B64;
use chrono::Utc;
pub use encrypted::EncryptedSqliteBackend;
use rand::RngCore;
use sha2::{Digest, Sha256};
use std::collections::HashMap;
use std::sync::{Arc, Mutex, RwLock};

const KEYRING_SERVICE: &str = "com.xiongzhanggui.ozontoolbox";
const LAST_ACTIVE_USER_KEY: &str = "auth.last_active_user_id";

pub struct AuthStore {
    db: Arc<Database>,
    primary: Arc<dyn SecretBackend>,
    fallback: Option<Arc<dyn SecretBackend>>,
    access_tokens: RwLock<HashMap<String, String>>,
}

impl AuthStore {
    pub fn new(db: Arc<Database>, app_data_dir: &str) -> Self {
        let key = EncryptedSqliteBackend::derive_device_key(app_data_dir);
        let fallback = Arc::new(EncryptedSqliteBackend::new(db.clone(), key));
        Self::with_primary_and_fallback(db, Arc::new(OsKeyringBackend), fallback)
    }

    pub fn with_backend(db: Arc<Database>, backend: Arc<dyn SecretBackend>) -> Self {
        Self { db, primary: backend, fallback: None, access_tokens: RwLock::new(HashMap::new()) }
    }

    pub fn with_primary_and_fallback(
        db: Arc<Database>,
        primary: Arc<dyn SecretBackend>,
        fallback: Arc<dyn SecretBackend>,
    ) -> Self {
        Self { db, primary, fallback: Some(fallback), access_tokens: RwLock::new(HashMap::new()) }
    }

    pub fn save_tokens(&self, payload: AuthTokensPayload) -> Result<()> {
        if payload.user_id.trim().is_empty() || payload.refresh_token.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("user_id and refresh_token are required".into()));
        }

        if let Err(primary_err) = self.primary.set(&payload.user_id, &payload.refresh_token) {
            match &self.fallback {
                Some(fb) => fb.set(&payload.user_id, &payload.refresh_token)?,
                None => return Err(primary_err),
            }
        }

        {
            let mut guard = self
                .access_tokens
                .write()
                .map_err(|_| ToolboxError::SecretStore("access token lock poisoned".into()))?;
            match payload.access_token {
                Some(at) if !at.is_empty() => {
                    guard.insert(payload.user_id.clone(), at);
                }
                _ => {
                    guard.remove(&payload.user_id);
                }
            }
        }

        self.db.set_setting(LAST_ACTIVE_USER_KEY, &payload.user_id, None)?;
        Ok(())
    }

    pub fn load_tokens(&self, user_id: Option<&str>) -> Result<Option<AuthTokensPayload>> {
        let target_uid = match self.resolve_target_user_id(user_id)? {
            Some(uid) => uid,
            None => return Ok(None),
        };

        let refresh_token = match self.primary.get(&target_uid) {
            Ok(Some(token)) => Some(token),
            other => match &self.fallback {
                Some(fb) => fb.get(&target_uid)?,
                None => other?,
            },
        };

        let Some(refresh_token) = refresh_token else {
            return Ok(None);
        };

        let access_token = self
            .access_tokens
            .read()
            .map_err(|_| ToolboxError::SecretStore("access token lock poisoned".into()))?
            .get(&target_uid)
            .cloned();

        Ok(Some(AuthTokensPayload { user_id: target_uid, refresh_token, access_token }))
    }

    pub fn clear_tokens(&self, user_id: Option<&str>) -> Result<()> {
        let target_uid = match self.resolve_target_user_id(user_id)? {
            Some(uid) => uid,
            None => return Ok(()),
        };

        let primary_res = self.primary.delete(&target_uid);
        if let Some(fb) = &self.fallback {
            fb.delete(&target_uid)?;
        } else {
            primary_res?;
        }

        {
            let mut guard = self
                .access_tokens
                .write()
                .map_err(|_| ToolboxError::SecretStore("access token lock poisoned".into()))?;
            guard.remove(&target_uid);
        }

        if let Some(last) = self.db.get_setting(LAST_ACTIVE_USER_KEY, None)?
            && last.value == target_uid
        {
            self.db.delete_setting(LAST_ACTIVE_USER_KEY, None)?;
        }
        Ok(())
    }

    fn resolve_target_user_id(&self, user_id: Option<&str>) -> Result<Option<String>> {
        if let Some(uid) = user_id
            && !uid.trim().is_empty()
        {
            return Ok(Some(uid.to_string()));
        }
        Ok(self.db.get_setting(LAST_ACTIVE_USER_KEY, None)?.map(|e| e.value))
    }
}
