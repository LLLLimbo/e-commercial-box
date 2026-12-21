use super::{Api, Result};
use crate::project::list;
use chrono::{DateTime, Utc};
use serde::Deserialize;
use serde_json::{Value, json};

#[derive(Debug, Clone, Copy, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Quota {
    pub available_quota: i64,
    pub frozen_quota: i64,
    pub total_generated: i64,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Credit {
    pub added_quota: i64,
    pub available_quota: i64,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Entry {
    pub id: String,
    pub change_type: String,
    pub delta_available: i64,
    pub delta_frozen: i64,
    pub balance_after: i64,
    pub frozen_after: i64,
    pub ref_id: Option<String>,
    pub created_at: DateTime<Utc>,
}

impl Entry {
    pub fn label(&self) -> &'static str {
        match self.change_type.as_str() {
            "redeem" => "兑换到账",
            "reserve" => "任务冻结",
            "deduct" => "生成扣除",
            "release" => "解冻返还",
            _ => "额度调整",
        }
    }
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Announcement {
    pub id: String,
    pub title: String,
    pub body_md: String,
    pub display_mode: String,
    pub level: String,
    #[serde(default)]
    pub is_pinned: bool,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Support {
    pub id: String,
    pub name: String,
    pub description: String,
    pub join_status: String,
    pub qr_public_url: String,
}

pub async fn support_qr(url: &str) -> Result<Vec<u8>> {
    use super::ApiError;
    let url = reqwest::Url::parse(url).map_err(|_| ApiError::InvalidData)?;
    if url.scheme() != "https" && !(cfg!(debug_assertions) && url.host_str() == Some("127.0.0.1")) {
        return Err(ApiError::InvalidData);
    }
    let client = reqwest::Client::builder()
        .timeout(std::time::Duration::from_secs(20))
        .redirect(reqwest::redirect::Policy::none())
        .build()?;
    let mut res = client.get(url).send().await?.error_for_status()?;
    let mut data = Vec::new();
    while let Some(bytes) = res.chunk().await? {
        if data.len() + bytes.len() > 8 * 1024 * 1024 {
            return Err(ApiError::InvalidData);
        }
        data.extend_from_slice(&bytes);
    }
    Ok(data)
}

#[derive(Debug, Clone, Deserialize)]
pub struct Page<T> {
    #[serde(deserialize_with = "list", bound(deserialize = "T: Deserialize<'de>"))]
    pub items: Vec<T>,
    #[serde(default)]
    pub total: usize,
    #[serde(default)]
    pub page: usize,
}

impl Api {
    pub async fn quota(&self) -> Result<Quota> {
        self.get("/quota/summary").await
    }
    pub async fn redeem(&self, code: &str, key: &str) -> Result<Credit> {
        self.post("/quota/redeem", json!({"deviceId":"desktop-main","code":code.trim()}), Some(key)).await
    }
    pub async fn ledger(&self, page: usize) -> Result<Page<Entry>> {
        self.get(&format!("/quota/ledger?page={page}&pageSize=20")).await
    }
    pub async fn announcements(&self) -> Result<Vec<Announcement>> {
        let mut items = self.get::<Page<Announcement>>("/announcements").await?.items;
        items.sort_by_key(|a| (a.level != "urgent", !a.is_pinned, a.display_mode != "modal"));
        Ok(items)
    }
    pub async fn support(&self) -> Result<Vec<Support>> {
        Ok(self.get::<Page<Support>>("/support-groups").await?.items)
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
