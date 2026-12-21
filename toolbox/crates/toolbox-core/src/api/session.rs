use super::{Api, ApiError, Result, VERSION};
use crate::models::AuthTokensPayload;
use serde::{Deserialize, Serialize};
use serde_json::json;
use std::time::Duration;
use tokio::task::spawn_blocking;

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Profile {
    pub id: String,
    pub phone: String,
    pub available_quota: i64,
    pub frozen_quota: i64,
    pub total_generated: i64,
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

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct Session {
    user: Profile,
    access_token: String,
    refresh_token: String,
}

impl Api {
    async fn persist(&self, session: Session, slot: &mut Option<AuthTokensPayload>) -> Result<Profile> {
        self.check()?;
        let tokens = AuthTokensPayload {
            user_id: session.user.id.clone(),
            refresh_token: session.refresh_token,
            access_token: Some(session.access_token),
        };
        let auth = self.auth.clone();
        let copy = tokens.clone();
        spawn_blocking(move || auth.save_tokens(copy)).await??;
        *slot = Some(tokens);
        Ok(session.user)
    }

    pub async fn login(&self, phone: &str, password: &str, sms: Option<&str>) -> Result<Profile> {
        let mut data = json!({"phone":phone.trim(),"password":password,"deviceId":"desktop-main",
            "appVersion":VERSION,"platform":if self.platform.starts_with("macos"){"macos"}else{"windows"}});
        let path = if let Some(code) = sms {
            data["smsCode"] = json!(code.trim());
            "/auth/register"
        } else {
            "/auth/login"
        };
        let mut slot = self.tokens.lock().await;
        let session = self.auth_call(path, data).await?;
        self.persist(session, &mut slot).await
    }

    pub async fn restore(&self) -> Result<Resume> {
        let mut slot = self.tokens.lock().await;
        if slot.is_none() {
            let auth = self.auth.clone();
            *slot = spawn_blocking(move || auth.load_tokens(None)).await??;
        }
        let Some(saved) = slot.as_mut() else { return Ok(Resume::SignedOut) };
        let id = saved.user_id.clone();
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
        slot.as_ref().and_then(|t| t.access_token.clone()).ok_or(ApiError::Expired)
    }

    async fn refresh(&self, slot: &mut Option<AuthTokensPayload>) -> Result<Profile> {
        let prev = slot.as_ref().ok_or(ApiError::Expired)?;
        let data = json!({"refreshToken":prev.refresh_token,"appVersion":VERSION});
        match self.auth_call::<Session>("/auth/refresh", data).await {
            Ok(auth) if auth.user.id == prev.user_id => self.persist(auth, slot).await,
            Ok(_) | Err(ApiError::Rejected { status: 401 | 403, .. }) => {
                self.clear(slot).await?;
                Err(ApiError::Expired)
            }
            Err(e) => Err(e),
        }
    }

    async fn clear(&self, slot: &mut Option<AuthTokensPayload>) -> Result<()> {
        if let Some(tokens) = slot.take() {
            let store = self.auth.clone();
            spawn_blocking(move || store.clear_tokens(Some(&tokens.user_id))).await??;
        }
        Ok(())
    }

    pub async fn logout(&self) -> Result<()> {
        self.stop();
        let mut slot = self.tokens.lock().await;
        let access = slot.as_ref().and_then(|t| t.access_token.clone());
        self.clear(&mut slot).await?;
        if let Some(token) = access
            && !self.blocked()
        {
            let _ = self
                .request(reqwest::Method::POST, "/auth/logout")
                .bearer_auth(token)
                .timeout(Duration::from_secs(5))
                .send()
                .await;
        }
        Ok(())
    }
}
