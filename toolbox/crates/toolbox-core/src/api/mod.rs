mod account;
mod error;
mod oidc;
mod oidc_loopback;
mod oidc_token;
mod session;
mod sso;
mod transport;
mod updates;
mod uploads;
mod watch;
mod workflow;

pub use account::*;
pub use error::*;
pub use oidc::{AuthConfig, FirstScreen};
pub use session::{Profile, Resume};
pub use sso::SsoFlow;
pub use updates::*;

use crate::{auth_store::AuthStore, models::AuthTokensPayload};
use reqwest::{Client, Method, Response, StatusCode, Url};
use serde::{Deserialize, de::DeserializeOwned};
use serde_json::Value;
use std::{
    sync::{
        Arc,
        atomic::{AtomicBool, Ordering},
    },
    time::Duration,
};
use tokio::sync::Mutex;
use tokio_util::sync::CancellationToken;

pub const VERSION: &str = env!("CARGO_PKG_VERSION");
pub const ORIGIN: &str = "https://ecommercialbox.xzg.info";

pub fn platform() -> &'static str {
    if cfg!(all(target_os = "macos", target_arch = "aarch64")) {
        "macos-aarch64"
    } else if cfg!(target_os = "macos") {
        "macos-x86_64"
    } else {
        "windows-x86_64"
    }
}

#[derive(Deserialize)]
struct Envelope {
    code: String,
    #[serde(default)]
    data: Value,
}

pub struct Api {
    pub(crate) client: Client,
    pub(crate) base: String,
    pub(crate) platform: String,
    auth: Arc<AuthStore>,
    tokens: Mutex<Option<AuthTokensPayload>>,
    oidc_config: Mutex<Option<AuthConfig>>,
    sso_cancel: std::sync::Mutex<CancellationToken>,
    blocked: AtomicBool,
    stopped: CancellationToken,
}

impl Api {
    pub fn new(origin: &str, platform: &str, auth: Arc<AuthStore>) -> Result<Self> {
        let base = origin.trim_end_matches('/');
        let url = Url::parse(base).map_err(|_| ApiError::InvalidData)?;
        let local = matches!(url.host_str(), Some("127.0.0.1" | "localhost" | "[::1]"));
        if base != ORIGIN && !(cfg!(debug_assertions) && local && url.scheme() == "http") {
            return Err(ApiError::InvalidData);
        }
        let client = Client::builder()
            .connect_timeout(Duration::from_secs(10))
            .redirect(reqwest::redirect::Policy::none())
            .build()?;
        Ok(Self {
            client,
            base: format!("{base}/api/v1"),
            platform: platform.into(),
            auth,
            tokens: Mutex::default(),
            oidc_config: Mutex::default(),
            sso_cancel: std::sync::Mutex::new(CancellationToken::new()),
            blocked: AtomicBool::new(false),
            stopped: CancellationToken::new(),
        })
    }

    pub fn blocked(&self) -> bool {
        self.blocked.load(Ordering::Acquire)
    }
    pub fn stop(&self) {
        self.stopped.cancel()
    }
    pub fn cancellation(&self) -> CancellationToken {
        self.stopped.clone()
    }

    fn check(&self) -> Result<()> {
        if self.blocked() {
            return Err(ApiError::Upgrade);
        }
        if self.stopped.is_cancelled() {
            return Err(ApiError::Expired);
        }
        Ok(())
    }
}
