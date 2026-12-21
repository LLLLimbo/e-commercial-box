use super::*;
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
        let cipher =
            Aes256Gcm::new_from_slice(&self.key).map_err(|e| ToolboxError::SecretStore(e.to_string()))?;
        let mut nonce_bytes = [0u8; 12];
        rand::thread_rng().fill_bytes(&mut nonce_bytes);
        let nonce = Nonce::from_slice(&nonce_bytes);

        let ciphertext =
            cipher.encrypt(nonce, secret.as_bytes()).map_err(|e| ToolboxError::SecretStore(e.to_string()))?;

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
        let nonce_bytes = B64.decode(raw.nonce_b64).map_err(|e| ToolboxError::SecretStore(e.to_string()))?;
        let ciphertext =
            B64.decode(raw.ciphertext_b64).map_err(|e| ToolboxError::SecretStore(e.to_string()))?;

        if nonce_bytes.len() != 12 {
            return Err(ToolboxError::SecretStore("invalid nonce length".into()));
        }
        let cipher =
            Aes256Gcm::new_from_slice(&self.key).map_err(|e| ToolboxError::SecretStore(e.to_string()))?;
        let plaintext = cipher
            .decrypt(Nonce::from_slice(&nonce_bytes), ciphertext.as_slice())
            .map_err(|e| ToolboxError::SecretStore(e.to_string()))?;

        String::from_utf8(plaintext).map(Some).map_err(|e| ToolboxError::SecretStore(e.to_string()))
    }

    fn delete(&self, user_id: &str) -> Result<()> {
        self.db.delete_fallback_secret(user_id)
    }
}
