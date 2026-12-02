use crate::db::Database;
use crate::error::{Result, ToolboxError};
use crate::models::AuthTokensPayload;
use aes_gcm::aead::{Aead, KeyInit};
use aes_gcm::{Aes256Gcm, Nonce};
use base64::engine::general_purpose::STANDARD as B64;
use base64::Engine;
use chrono::Utc;
use rand::RngCore;
use sha2::{Digest, Sha256};
use std::collections::HashMap;
use std::sync::{Arc, Mutex, RwLock};

const KEYRING_SERVICE: &str = "com.xiongzhanggui.ozontoolbox";
const LAST_ACTIVE_USER_KEY: &str = "auth.last_active_user_id";

pub trait SecretBackend: Send + Sync {
    fn set(&self, user_id: &str, secret: &str) -> Result<()>;
    fn get(&self, user_id: &str) -> Result<Option<String>>;
    fn delete(&self, user_id: &str) -> Result<()>;
}

pub struct OsKeyringBackend;

impl OsKeyringBackend {
    fn entry(user_id: &str) -> Result<keyring::Entry> {
        let account = format!("refresh_token:{user_id}");
        keyring::Entry::new(KEYRING_SERVICE, &account)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))
    }
}

impl SecretBackend for OsKeyringBackend {
    fn set(&self, user_id: &str, secret: &str) -> Result<()> {
        let entry = Self::entry(user_id)?;
        entry
            .set_password(secret)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))
    }

    fn get(&self, user_id: &str) -> Result<Option<String>> {
        let entry = Self::entry(user_id)?;
        match entry.get_password() {
            Ok(val) => Ok(Some(val)),
            Err(keyring::Error::NoEntry) => Ok(None),
            Err(e) => Err(ToolboxError::SecretStore(e.to_string())),
        }
    }

    fn delete(&self, user_id: &str) -> Result<()> {
        let entry = Self::entry(user_id)?;
        match entry.delete_credential() {
            Ok(()) | Err(keyring::Error::NoEntry) => Ok(()),
            Err(e) => Err(ToolboxError::SecretStore(e.to_string())),
        }
    }
}

#[derive(Default)]
pub struct InMemorySecretBackend {
    secrets: Mutex<HashMap<String, String>>,
}

impl SecretBackend for InMemorySecretBackend {
    fn set(&self, user_id: &str, secret: &str) -> Result<()> {
        let mut guard = self
            .secrets
            .lock()
            .map_err(|_| ToolboxError::SecretStore("memory backend poisoned".into()))?;
        guard.insert(user_id.to_string(), secret.to_string());
        Ok(())
    }

    fn get(&self, user_id: &str) -> Result<Option<String>> {
        let guard = self
            .secrets
            .lock()
            .map_err(|_| ToolboxError::SecretStore("memory backend poisoned".into()))?;
        Ok(guard.get(user_id).cloned())
    }

    fn delete(&self, user_id: &str) -> Result<()> {
        let mut guard = self
            .secrets
            .lock()
            .map_err(|_| ToolboxError::SecretStore("memory backend poisoned".into()))?;
        guard.remove(user_id);
        Ok(())
    }
}

pub struct EncryptedSqliteBackend {
    db: Arc<Database>,
    key: [u8; 32],
}

impl EncryptedSqliteBackend {
    pub fn new(db: Arc<Database>, key: [u8; 32]) -> Self {
        Self { db, key }
    }

    pub fn derive_device_key(app_data_dir: &str) -> [u8; 32] {
        let mut hasher = Sha256::new();
        hasher.update(b"bear-ozon-toolbox-fallback-v1:");
        hasher.update(app_data_dir.as_bytes());
        hasher.finalize().into()
    }
}

impl SecretBackend for EncryptedSqliteBackend {
    fn set(&self, user_id: &str, secret: &str) -> Result<()> {
        let cipher = Aes256Gcm::new_from_slice(&self.key)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;
        let mut nonce_bytes = [0u8; 12];
        rand::thread_rng().fill_bytes(&mut nonce_bytes);
        let nonce = Nonce::from_slice(&nonce_bytes);

        let ciphertext = cipher
            .encrypt(nonce, secret.as_bytes())
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;

        self.db.upsert_fallback_secret(
            user_id,
            &B64.encode(nonce_bytes),
            &B64.encode(ciphertext),
            Utc::now().timestamp(),
        )
    }

    fn get(&self, user_id: &str) -> Result<Option<String>> {
        let Some(raw) = self.db.get_raw_fallback_secret(user_id)? else {
            return Ok(None);
        };
        let nonce_bytes = B64
            .decode(raw.nonce_b64)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;
        let ciphertext = B64
            .decode(raw.ciphertext_b64)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;

        if nonce_bytes.len() != 12 {
            return Err(ToolboxError::SecretStore("invalid nonce length".into()));
        }
        let cipher = Aes256Gcm::new_from_slice(&self.key)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;
        let plaintext = cipher
            .decrypt(Nonce::from_slice(&nonce_bytes), ciphertext.as_slice())
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;

        String::from_utf8(plaintext)
            .map(Some)
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))
    }

    fn delete(&self, user_id: &str) -> Result<()> {
        self.db.delete_fallback_secret(user_id)
    }
}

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
        Self {
            db,
            primary: backend,
            fallback: None,
            access_tokens: RwLock::new(HashMap::new()),
        }
    }

    pub fn with_primary_and_fallback(
        db: Arc<Database>,
        primary: Arc<dyn SecretBackend>,
        fallback: Arc<dyn SecretBackend>,
    ) -> Self {
        Self {
            db,
            primary,
            fallback: Some(fallback),
            access_tokens: RwLock::new(HashMap::new()),
        }
    }

    pub fn save_tokens(&self, payload: AuthTokensPayload) -> Result<()> {
        if payload.user_id.trim().is_empty() || payload.refresh_token.trim().is_empty() {
            return Err(ToolboxError::InvalidInput(
                "user_id and refresh_token are required".into(),
            ));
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

        self.db
            .set_setting(LAST_ACTIVE_USER_KEY, &payload.user_id, None)?;
        Ok(())
    }

    pub fn load_tokens(&self, user_id: Option<&str>) -> Result<Option<AuthTokensPayload>> {
        let target_uid = match self.resolve_target_user_id(user_id)? {
            Some(uid) => uid,
            None => return Ok(None),
        };

        let refresh_token = match self.primary.get(&target_uid) {
            Ok(Some(token)) => Some(token),
            Ok(None) => match &self.fallback {
                Some(fb) => fb.get(&target_uid)?,
                None => None,
            },
            Err(primary_err) => match &self.fallback {
                Some(fb) => fb.get(&target_uid)?,
                None => return Err(primary_err),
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

        Ok(Some(AuthTokensPayload {
            user_id: target_uid,
            refresh_token,
            access_token,
        }))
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

        if let Some(last) = self.db.get_setting(LAST_ACTIVE_USER_KEY, None)? {
            if last.value == target_uid {
                self.db.delete_setting(LAST_ACTIVE_USER_KEY, None)?;
            }
        }
        Ok(())
    }

    fn resolve_target_user_id(&self, user_id: Option<&str>) -> Result<Option<String>> {
        if let Some(uid) = user_id {
            if !uid.trim().is_empty() {
                return Ok(Some(uid.to_string()));
            }
        }
        Ok(self
            .db
            .get_setting(LAST_ACTIVE_USER_KEY, None)?
            .map(|e| e.value))
    }
}
