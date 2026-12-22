use super::{ApiError, Result};
use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use rand::RngCore;
use reqwest::Url;
use serde::Deserialize;
use sha2::{Digest, Sha256};

fn default_token_use() -> String {
    "id_token".into()
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum FirstScreen {
    SignIn,
    Register,
}

impl FirstScreen {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::SignIn => "sign_in",
            Self::Register => "register",
        }
    }
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct AuthConfig {
    pub provider: String,
    pub issuer: String,
    pub authorization_endpoint: String,
    pub token_endpoint: String,
    pub revocation_endpoint: String,
    #[serde(default)]
    pub end_session_endpoint: String,
    pub client_id: String,
    #[serde(default)]
    pub resource: String,
    #[serde(default = "default_token_use")]
    pub token_use: String,
    pub scopes: String,
    pub redirect_ports: Vec<u16>,
    #[serde(default)]
    pub legacy_auth_enabled: bool,
}

impl AuthConfig {
    pub fn uses_id_token(&self) -> bool {
        self.resource.trim().is_empty() || self.token_use == "id_token"
    }

    pub fn validate(&self) -> Result<()> {
        if self.provider != "logto" || self.client_id.trim().is_empty() || self.redirect_ports.is_empty() {
            return Err(ApiError::InvalidData);
        }
        for raw in
            [&self.issuer, &self.authorization_endpoint, &self.token_endpoint, &self.revocation_endpoint]
        {
            validate_endpoint(raw)?;
        }
        Ok(())
    }
}

fn validate_endpoint(raw: &str) -> Result<()> {
    let url = Url::parse(raw).map_err(|_| ApiError::InvalidData)?;
    let local = matches!(url.host_str(), Some("127.0.0.1" | "localhost" | "[::1]"));
    let allow_http = cfg!(any(debug_assertions, test)) && local;
    if url.scheme() == "https" || (allow_http && url.scheme() == "http") {
        Ok(())
    } else {
        Err(ApiError::InvalidData)
    }
}

#[derive(Debug, Clone)]
pub struct OidcChallenge {
    pub auth_url: String,
    pub redirect_uri: String,
    pub state: String,
    pub verifier: String,
    pub nonce: String,
}

pub fn random_token() -> String {
    let mut bytes = [0u8; 32];
    rand::thread_rng().fill_bytes(&mut bytes);
    URL_SAFE_NO_PAD.encode(bytes)
}

pub fn build_challenge(cfg: &AuthConfig, redirect_uri: &str, screen: FirstScreen) -> Result<OidcChallenge> {
    let verifier = random_token();
    let state = random_token();
    let nonce = random_token();
    let code_challenge = URL_SAFE_NO_PAD.encode(Sha256::digest(verifier.as_bytes()));
    let mut params = vec![
        ("client_id", cfg.client_id.as_str()),
        ("redirect_uri", redirect_uri),
        ("response_type", "code"),
        ("scope", cfg.scopes.as_str()),
        ("state", state.as_str()),
        ("nonce", nonce.as_str()),
        ("code_challenge", code_challenge.as_str()),
        ("code_challenge_method", "S256"),
        ("first_screen", screen.as_str()),
        ("prompt", "consent"),
    ];
    if !cfg.uses_id_token() {
        params.push(("resource", cfg.resource.trim()));
    }
    let url =
        Url::parse_with_params(&cfg.authorization_endpoint, &params).map_err(|_| ApiError::InvalidData)?;
    Ok(OidcChallenge { auth_url: url.into(), redirect_uri: redirect_uri.into(), state, verifier, nonce })
}
