use super::{ApiError, Result, oidc::AuthConfig};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use reqwest::{Client, StatusCode, Url, header::CONTENT_TYPE};
use serde::Deserialize;
use serde_json::Value;
use std::time::Duration;

#[derive(Debug, Clone)]
pub struct OidcTokens {
    pub bearer: String,
    pub refresh_token: String,
}

#[derive(Deserialize)]
struct TokenResponse {
    #[serde(default)]
    access_token: String,
    #[serde(default)]
    id_token: String,
    #[serde(default)]
    refresh_token: String,
}

pub async fn exchange_code(
    client: &Client,
    cfg: &AuthConfig,
    code: &str,
    redirect_uri: &str,
    verifier: &str,
    expected_nonce: &str,
) -> Result<OidcTokens> {
    let mut pairs = vec![
        ("grant_type", "authorization_code"),
        ("client_id", cfg.client_id.as_str()),
        ("code", code),
        ("redirect_uri", redirect_uri),
        ("code_verifier", verifier),
    ];
    if !cfg.uses_id_token() {
        pairs.push(("resource", cfg.resource.trim()));
    }
    let resp = post_token(client, &cfg.token_endpoint, &pairs, false).await?;
    if !expected_nonce.is_empty()
        && !resp.id_token.is_empty()
        && !nonce_matches(&resp.id_token, expected_nonce)
    {
        return Err(ApiError::InvalidData);
    }
    extract_tokens(cfg, resp, None)
}

pub async fn refresh_tokens(client: &Client, cfg: &AuthConfig, refresh_token: &str) -> Result<OidcTokens> {
    let mut pairs = vec![
        ("grant_type", "refresh_token"),
        ("client_id", cfg.client_id.as_str()),
        ("refresh_token", refresh_token),
    ];
    if !cfg.uses_id_token() {
        pairs.push(("resource", cfg.resource.trim()));
    }
    let resp = post_token(client, &cfg.token_endpoint, &pairs, true).await?;
    extract_tokens(cfg, resp, Some(refresh_token))
}

pub async fn revoke_token(client: &Client, cfg: &AuthConfig, token: &str) {
    let body = form_body(&[
        ("client_id", cfg.client_id.as_str()),
        ("token", token),
        ("token_type_hint", "refresh_token"),
    ]);
    let _ = client
        .post(&cfg.revocation_endpoint)
        .header(CONTENT_TYPE, "application/x-www-form-urlencoded")
        .timeout(Duration::from_secs(5))
        .body(body)
        .send()
        .await;
}

async fn post_token(
    client: &Client,
    endpoint: &str,
    pairs: &[(&str, &str)],
    refresh: bool,
) -> Result<TokenResponse> {
    let timeout = Duration::from_secs(if refresh { 8 } else { 20 });
    let res = client
        .post(endpoint)
        .header(CONTENT_TYPE, "application/x-www-form-urlencoded")
        .timeout(timeout)
        .body(form_body(pairs))
        .send()
        .await?;
    let status = res.status();
    if status == StatusCode::UPGRADE_REQUIRED {
        return Err(ApiError::Upgrade);
    }
    if !status.is_success() {
        if matches!(status, StatusCode::BAD_REQUEST | StatusCode::UNAUTHORIZED | StatusCode::FORBIDDEN) {
            return Err(if refresh {
                ApiError::Expired
            } else {
                ApiError::Rejected { status: status.as_u16(), code: "OIDC_TOKEN_REJECTED".into() }
            });
        }
        return Err(ApiError::Rejected { status: status.as_u16(), code: "OIDC_TOKEN_ERROR".into() });
    }
    serde_json::from_slice(&res.bytes().await?).map_err(|_| ApiError::InvalidData)
}

fn extract_tokens(cfg: &AuthConfig, resp: TokenResponse, prev_refresh: Option<&str>) -> Result<OidcTokens> {
    let bearer = if cfg.uses_id_token() { resp.id_token } else { resp.access_token };
    let refresh_token = if resp.refresh_token.is_empty() {
        prev_refresh.unwrap_or_default().to_owned()
    } else {
        resp.refresh_token
    };
    if bearer.trim().is_empty() || refresh_token.trim().is_empty() {
        return Err(ApiError::InvalidData);
    }
    Ok(OidcTokens { bearer, refresh_token })
}

fn nonce_matches(jwt: &str, expected: &str) -> bool {
    let Some(payload) = jwt.split('.').nth(1) else {
        return false;
    };
    let Ok(bytes) = URL_SAFE_NO_PAD.decode(payload) else {
        return false;
    };
    let Ok(val) = serde_json::from_slice::<Value>(&bytes) else {
        return false;
    };
    val.get("nonce").and_then(Value::as_str) == Some(expected)
}

fn form_body(pairs: &[(&str, &str)]) -> String {
    let mut ser = Url::parse("http://localhost").expect("static url");
    {
        let mut q = ser.query_pairs_mut();
        for (k, v) in pairs {
            q.append_pair(k, v);
        }
    }
    ser.query().unwrap_or_default().to_owned()
}
