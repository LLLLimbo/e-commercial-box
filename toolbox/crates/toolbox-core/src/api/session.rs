use super::{Api, ApiError, Result, VERSION};
use crate::models::AuthTokensPayload;
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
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

    pub async fn restore(&self) -> Result<Option<Profile>> {
        let mut slot = self.tokens.lock().await;
        let auth = self.auth.clone();
        let Some(saved) = spawn_blocking(move || auth.load_tokens(None)).await?? else { return Ok(None) };
        *slot = Some(saved);
        self.refresh(&mut slot).await.map(Some)
    }

    pub(super) async fn access(&self) -> Result<String> {
        self.check()?;
        self.tokens.lock().await.as_ref().and_then(|s| s.access_token.clone()).ok_or(ApiError::Expired)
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

    pub async fn send_sms(&self, phone: &str, register: bool) -> Result<u64> {
        let result: Value = self
            .auth_call(
                "/auth/sms/send",
                json!({"phone":phone.trim(),
            "purpose":if register{"register"}else{"reset_password"}}),
            )
            .await?;
        Ok(result["cooldownSeconds"].as_u64().unwrap_or(60))
    }

    pub async fn reset_password(&self, phone: &str, sms: &str, new: &str) -> Result<()> {
        self.auth_call::<Value>(
            "/auth/password/reset",
            json!({"phone":phone.trim(),"smsCode":sms.trim(),"newPassword":new}),
        )
        .await?;
        Ok(())
    }
    pub async fn change_password(&self, old: &str, new: &str) -> Result<()> {
        self.post::<Value>("/auth/password/change", json!({"oldPassword":old,"newPassword":new}), None)
            .await?;
        Ok(())
    }
}
