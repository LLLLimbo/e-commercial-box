use super::{
    Api, ApiError, AuthConfig, FirstScreen, Profile, Result,
    oidc::{self, OidcChallenge},
    oidc_loopback,
    oidc_token::{self, OidcTokens},
};
use crate::models::AuthTokensPayload;
use reqwest::Method;
use std::time::Duration;
use tokio::{net::TcpListener, task::spawn_blocking};
use tokio_util::sync::CancellationToken;

const SSO_TIMEOUT: Duration = Duration::from_secs(5 * 60);

/// Holds the active loopback listener and PKCE parameters for an in-flight SSO login.
pub struct SsoFlow {
    pub auth_url: String,
    cfg: AuthConfig,
    challenge: OidcChallenge,
    listener: TcpListener,
    cancel: CancellationToken,
}

impl Api {
    pub async fn auth_config(&self) -> Result<AuthConfig> {
        self.check()?;
        let res = self.request(Method::GET, "/auth/config").timeout(Duration::from_secs(10)).send().await?;
        let cfg: AuthConfig = self.decode(res).await?;
        cfg.validate()?;
        *self.oidc_config.lock().await = Some(cfg.clone());
        Ok(cfg)
    }

    pub(super) async fn cached_oidc_config(&self) -> Result<AuthConfig> {
        if let Some(cfg) = self.oidc_config.lock().await.clone() {
            return Ok(cfg);
        }
        self.auth_config().await
    }

    pub async fn prepare_sso(&self, screen: FirstScreen) -> Result<SsoFlow> {
        self.check()?;
        let cfg = self.auth_config().await?;
        let (listener, redirect_uri) = oidc_loopback::bind_loopback(&cfg.redirect_ports).await?;
        let challenge = oidc::build_challenge(&cfg, &redirect_uri, screen)?;
        let cancel = self.stopped.child_token();
        if let Ok(mut guard) = self.sso_cancel.lock() {
            let prev = std::mem::replace(&mut *guard, cancel.clone());
            prev.cancel();
        }
        Ok(SsoFlow { auth_url: challenge.auth_url.clone(), cfg, challenge, listener, cancel })
    }

    pub async fn complete_sso(&self, flow: SsoFlow) -> Result<Profile> {
        let cancel = flow.cancel.clone();
        let code =
            oidc_loopback::wait_for_callback(flow.listener, &flow.challenge.state, flow.cancel, SSO_TIMEOUT)
                .await?;
        let tokens = tokio::select! {
            _ = cancel.cancelled() => return Err(ApiError::Input("已取消登录".into())),
            res = oidc_token::exchange_code(
                &self.client,
                &flow.cfg,
                &code,
                &flow.challenge.redirect_uri,
                &flow.challenge.verifier,
                &flow.challenge.nonce,
            ) => res?,
        };
        let profile = tokio::select! {
            _ = cancel.cancelled() => return Err(ApiError::Input("已取消登录".into())),
            res = self.fetch_me(&tokens.bearer) => res?,
        };
        if cancel.is_cancelled() {
            return Err(ApiError::Input("已取消登录".into()));
        }
        self.check()?;
        let mut slot = self.tokens.lock().await;
        self.persist_tokens(&profile.id, &tokens, true, &mut slot).await?;
        Ok(profile)
    }

    pub fn cancel_sso(&self) {
        if let Ok(guard) = self.sso_cancel.lock() {
            guard.cancel();
        }
    }

    pub(super) async fn fetch_me(&self, bearer: &str) -> Result<Profile> {
        self.check()?;
        let res = self
            .request(Method::GET, "/auth/me")
            .bearer_auth(bearer)
            .timeout(Duration::from_secs(10))
            .send()
            .await?;
        self.decode(res).await
    }

    pub(super) async fn persist_tokens(
        &self,
        user_id: &str,
        tokens: &OidcTokens,
        save_access: bool,
        slot: &mut Option<AuthTokensPayload>,
    ) -> Result<()> {
        let access_token = save_access.then(|| tokens.bearer.clone());
        let payload = AuthTokensPayload {
            user_id: user_id.to_owned(),
            refresh_token: tokens.refresh_token.clone(),
            access_token,
        };
        let auth = self.auth.clone();
        let copy = payload.clone();
        let uid = user_id.to_owned();
        spawn_blocking(move || {
            auth.save_tokens(copy)?;
            auth.mark_provider(&uid, "logto")
        })
        .await??;
        *slot = Some(payload);
        Ok(())
    }

    pub(super) async fn clear(&self, slot: &mut Option<AuthTokensPayload>) -> Result<()> {
        if let Some(tokens) = slot.take() {
            let store = self.auth.clone();
            spawn_blocking(move || store.clear_tokens(Some(&tokens.user_id))).await??;
        }
        Ok(())
    }

    pub async fn logout(&self) -> Result<()> {
        self.cancel_sso();
        self.stop();
        let mut slot = self.tokens.lock().await;
        let saved = slot.clone();
        self.clear(&mut slot).await?;
        if let Some(tokens) = saved
            && !self.blocked()
        {
            let cfg = self.oidc_config.lock().await.clone();
            let revoke = async {
                if let Some(cfg) = cfg.as_ref() {
                    oidc_token::revoke_token(&self.client, cfg, &tokens.refresh_token).await;
                }
            };
            let backend_logout = async {
                if let Some(bearer) = tokens.access_token.as_deref() {
                    let _ = self
                        .request(Method::POST, "/auth/logout")
                        .bearer_auth(bearer)
                        .timeout(Duration::from_secs(5))
                        .send()
                        .await;
                }
            };
            tokio::join!(revoke, backend_logout);
        }
        Ok(())
    }
}
