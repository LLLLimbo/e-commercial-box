use super::*;
impl Database {
    pub fn mark_announcement_read(&self, user_id: &str, announcement_id: &str, read_at: i64) -> Result<()> {
        if user_id.trim().is_empty() || announcement_id.trim().is_empty() {
            return Err(ToolboxError::InvalidInput("user_id and announcement_id are required".into()));
        }
        let mut list = self.list_read_announcements(user_id)?;
        if list.iter().any(|r| r.announcement_id == announcement_id) {
            return Ok(());
        }
        list.push(ReadAnnouncementRecord {
            user_id: user_id.to_string(),
            announcement_id: announcement_id.to_string(),
            read_at,
        });
        list.sort_by_key(|a| std::cmp::Reverse(a.read_at));
        let json = serde_json::to_string(&list)
            .map_err(|e| ToolboxError::Database(format!("serialize read announcements: {e}")))?;
        self.set_setting(READ_ANNOUNCEMENTS_KEY, &json, Some(user_id))?;
        Ok(())
    }

    pub fn list_read_announcements(&self, user_id: &str) -> Result<Vec<ReadAnnouncementRecord>> {
        let Some(entry) = self.get_setting(READ_ANNOUNCEMENTS_KEY, Some(user_id))? else {
            return Ok(Vec::new());
        };
        let mut list: Vec<ReadAnnouncementRecord> = serde_json::from_str(&entry.value)
            .map_err(|e| ToolboxError::Database(format!("parse read announcements: {e}")))?;
        list.sort_by_key(|a| std::cmp::Reverse(a.read_at));
        Ok(list)
    }

    pub fn upsert_fallback_secret(
        &self,
        user_id: &str,
        nonce_b64: &str,
        ciphertext_b64: &str,
        updated_at: i64,
    ) -> Result<()> {
        let payload = RawFallbackSecret {
            user_id: user_id.to_string(),
            nonce_b64: nonce_b64.to_string(),
            ciphertext_b64: ciphertext_b64.to_string(),
            updated_at,
        };
        let json = serde_json::to_string(&payload)
            .map_err(|e| ToolboxError::Database(format!("serialize fallback secret: {e}")))?;
        self.set_setting(AUTH_FALLBACK_SECRET_KEY, &json, Some(user_id))?;
        Ok(())
    }

    pub fn get_raw_fallback_secret(&self, user_id: &str) -> Result<Option<RawFallbackSecret>> {
        let Some(entry) = self.get_setting(AUTH_FALLBACK_SECRET_KEY, Some(user_id))? else {
            return Ok(None);
        };
        let parsed: RawFallbackSecret = serde_json::from_str(&entry.value)
            .map_err(|e| ToolboxError::Database(format!("parse fallback secret: {e}")))?;
        Ok(Some(parsed))
    }

    pub fn delete_fallback_secret(&self, user_id: &str) -> Result<()> {
        self.delete_setting(AUTH_FALLBACK_SECRET_KEY, Some(user_id))
    }
}
