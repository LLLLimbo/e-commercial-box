use super::{AUTH_PROVIDER_KEY, AuthStore, LAST_ACTIVE_USER_KEY, Result};

impl AuthStore {
    pub fn mark_provider(&self, user_id: &str, provider: &str) -> Result<()> {
        self.db.set_setting(AUTH_PROVIDER_KEY, provider, Some(user_id))?;
        Ok(())
    }

    pub fn provider_of(&self, user_id: &str) -> Result<Option<String>> {
        Ok(self.db.get_setting(AUTH_PROVIDER_KEY, Some(user_id))?.map(|e| e.value))
    }

    pub(super) fn resolve_target_user_id(&self, user_id: Option<&str>) -> Result<Option<String>> {
        if let Some(uid) = user_id
            && !uid.trim().is_empty()
        {
            return Ok(Some(uid.to_string()));
        }
        Ok(self.db.get_setting(LAST_ACTIVE_USER_KEY, None)?.map(|e| e.value))
    }
}
