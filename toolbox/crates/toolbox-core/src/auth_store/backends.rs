use super::*;
pub trait SecretBackend: Send + Sync {
    fn set(&self, user_id: &str, secret: &str) -> Result<()>;
    fn get(&self, user_id: &str) -> Result<Option<String>>;
    fn delete(&self, user_id: &str) -> Result<()>;
}

pub struct OsKeyringBackend;

impl OsKeyringBackend {
    fn entry(user_id: &str) -> Result<keyring::Entry> {
        let account = format!("refresh_token:{user_id}");
        keyring::Entry::new(KEYRING_SERVICE, &account).map_err(|e| ToolboxError::SecretStore(e.to_string()))
    }
}

impl SecretBackend for OsKeyringBackend {
    fn set(&self, user_id: &str, secret: &str) -> Result<()> {
        let entry = Self::entry(user_id)?;
        entry.set_password(secret).map_err(|e| ToolboxError::SecretStore(e.to_string()))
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
        let mut guard =
            self.secrets.lock().map_err(|_| ToolboxError::SecretStore("memory backend poisoned".into()))?;
        guard.insert(user_id.to_string(), secret.to_string());
        Ok(())
    }

    fn get(&self, user_id: &str) -> Result<Option<String>> {
        let guard =
            self.secrets.lock().map_err(|_| ToolboxError::SecretStore("memory backend poisoned".into()))?;
        Ok(guard.get(user_id).cloned())
    }

    fn delete(&self, user_id: &str) -> Result<()> {
        let mut guard =
            self.secrets.lock().map_err(|_| ToolboxError::SecretStore("memory backend poisoned".into()))?;
        guard.remove(user_id);
        Ok(())
    }
}
