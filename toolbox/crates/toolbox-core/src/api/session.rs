use super::{Api, ApiError, Result, oidc_token};
use crate::models::AuthTokensPayload;
use serde::{Deserialize, Serialize};
use tokio::task::spawn_blocking;

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Profile {
    pub id: String,
    pub phone: String,
    pub available_quota: i64,
    pub frozen_quota: i64,
    pub total_generated: i64,
    #[serde(default)]
    pub has_password: bool,
    #[serde(default)]
    pub auth_provider: String,
}

impl Profile {
    pub fn masked_phone(&self) -> String {
        let p = &self.phone;
        if p.len() == 11 && p.is_ascii() {
            format!("{}****{}", &p[..3], &p[7..])
        } else if p.contains('*') {
            p.clone()
        } else {
            "已登录".into()
        }
    }
}

/// A local session has a device credential but no access to authenticated requests.
pub enum Resume {
    SignedOut,
    Online(Profile),
    Local(String),
}

impl Api {
    pub async fn restore(&self) -> Result<Resume> {
        let mut slot = self.tokens.lock().await;
        if slot.is_none() {
            let auth = self.auth.clone();
            *slot = spawn_blocking(move || auth.load_tokens(None)).await??;
        }
        let Some(saved) = slot.as_mut() else { return Ok(Resume::SignedOut) };
        let id = saved.user_id.clone();
        let auth = self.auth.clone();
        let uid = id.clone();
        let provider = spawn_blocking(move || auth.provider_of(&uid)).await??;
        if provider.as_deref() != Some("logto") {
            self.clear(&mut slot).await?;
            return Ok(Resume::SignedOut);
        }
        saved.access_token = None;
        match self.refresh(&mut slot).await {
            Ok(user) => Ok(Resume::Online(user)),
            Err(ApiError::Network | ApiError::Upgrade | ApiError::Rejected { status: 500..=599, .. }) => {
                Ok(Resume::Local(id))
            }
            Err(error) => Err(error),
        }
    }

    pub(super) async fn access(&self) -> Result<String> {
        self.check()?;
        let slot = self.tokens.lock().await;
        let saved = slot.as_ref().ok_or(ApiError::Expired)?;
        saved.access_token.clone().ok_or(ApiError::Network)
    }

    pub(super) async fn refresh_if_needed(&self, observed: &str) -> Result<String> {
        let mut slot = self.tokens.lock().await;
        if slot.as_ref().and_then(|t| t.access_token.as_deref()) == Some(observed) {
            self.refresh(&mut slot).await?;
        }
        let saved = slot.as_ref().ok_or(ApiError::Expired)?;
        saved.access_token.clone().ok_or(ApiError::Network)
    }

    async fn refresh(&self, slot: &mut Option<AuthTokensPayload>) -> Result<Profile> {
        let prev = slot.as_ref().ok_or(ApiError::Expired)?.clone();
        let cfg = self.cached_oidc_config().await?;
        let tokens = match oidc_token::refresh_tokens(&self.client, &cfg, &prev.refresh_token).await {
            Ok(t) => t,
            Err(ApiError::Expired) => {
                self.clear(slot).await?;
                return Err(ApiError::Expired);
            }
            Err(ApiError::Upgrade) => {
                self.blocked.store(true, std::sync::atomic::Ordering::Release);
                return Err(ApiError::Upgrade);
            }
            Err(e) => return Err(e),
        };
        // Persist rotated refresh token with access_token=None before calling /auth/me.
        self.persist_tokens(&prev.user_id, &tokens, false, slot).await?;
        match self.fetch_me(&tokens.bearer).await {
            Ok(profile) if profile.id == prev.user_id => {
                self.persist_tokens(&prev.user_id, &tokens, true, slot).await?;
                Ok(profile)
            }
            Ok(_) | Err(ApiError::Rejected { status: 401 | 403, .. }) => {
                self.clear(slot).await?;
                Err(ApiError::Expired)
            }
            Err(e) => Err(e),
        }
    }
}
