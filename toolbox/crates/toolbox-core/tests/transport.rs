use base64::{Engine, engine::general_purpose::URL_SAFE_NO_PAD};
use serde_json::{Value, json};
use std::sync::Arc;
use tokio::net::TcpListener;
use toolbox_core::{
    api::{Api, ApiError, FirstScreen, Resume},
    auth_store::{AuthStore, InMemorySecretBackend},
    db::Database,
    models::AuthTokensPayload,
};
use wiremock::matchers::{body_string_contains, header, method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

fn ok(data: Value) -> ResponseTemplate {
    ResponseTemplate::new(200).set_body_json(json!({"code":"OK","data":data}))
}

fn fake_jwt(nonce: &str, label: &str) -> String {
    let head = URL_SAFE_NO_PAD.encode(r#"{"alg":"ES384","typ":"JWT"}"#);
    let body = URL_SAFE_NO_PAD.encode(json!({"sub":"logto-u","nonce":nonce,"jti":label}).to_string());
    format!("{head}.{body}.sig")
}

fn profile(has_password: bool) -> Value {
    json!({"id":"u","phone":"13800001111","availableQuota":5,"frozenQuota":0,"totalGenerated":0,"hasPassword":has_password,"authProvider":"logto"})
}

fn auth_cfg(server: &MockServer, resource: &str, ports: &[u16]) -> Value {
    let iss = format!("{}/oidc", server.uri());
    json!({
        "provider": "logto",
        "issuer": iss,
        "authorizationEndpoint": format!("{iss}/auth"),
        "tokenEndpoint": format!("{iss}/token"),
        "revocationEndpoint": format!("{iss}/token/revocation"),
        "endSessionEndpoint": format!("{iss}/session/end"),
        "clientId": "desktop-test",
        "resource": resource,
        "tokenUse": if resource.is_empty() { "id_token" } else { "access_token" },
        "scopes": "openid profile phone offline_access",
        "redirectPorts": ports,
        "legacyAuthEnabled": false
    })
}

fn free_port() -> u16 {
    let l = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    l.local_addr().unwrap().port()
}

fn url_param(raw: &str, key: &str) -> String {
    reqwest::Url::parse(raw)
        .unwrap()
        .query_pairs()
        .find(|(k, _)| k == key)
        .map(|(_, v)| v.into_owned())
        .unwrap()
}

pub fn setup(server: &MockServer) -> (Api, Arc<AuthStore>) {
    let db = Arc::new(Database::open(":memory:").unwrap());
    let auth = Arc::new(AuthStore::with_backend(db, Arc::new(InMemorySecretBackend::default())));
    (Api::new(&server.uri(), "windows-x86_64", auth.clone()).unwrap(), auth)
}

async fn login(server: &MockServer, api: &Api) -> String {
    let port = free_port();
    let cfg_mock = Mock::given(method("GET"))
        .and(path("/api/v1/auth/config"))
        .respond_with(ok(auth_cfg(server, "", &[port])))
        .mount_as_scoped(server)
        .await;
    let flow = api.prepare_sso(FirstScreen::SignIn).await.unwrap();
    drop(cfg_mock);
    assert!(flow.auth_url.contains("code_challenge_method=S256"));
    assert!(flow.auth_url.contains("first_screen=sign_in"));
    assert!(flow.auth_url.contains("prompt=consent"));
    assert!(!flow.auth_url.contains("resource="));
    let state = url_param(&flow.auth_url, "state");
    let nonce = url_param(&flow.auth_url, "nonce");
    let redirect_uri = url_param(&flow.auth_url, "redirect_uri");
    let id_tok = fake_jwt(&nonce, "old");
    let tok_mock = Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .and(body_string_contains("grant_type=authorization_code"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "id_token": id_tok,
            "access_token": "opaque-unused",
            "refresh_token": "refresh-old"
        })))
        .expect(1)
        .mount_as_scoped(server)
        .await;
    let me_mock = Mock::given(method("GET"))
        .and(path("/api/v1/auth/me"))
        .and(header("authorization", format!("Bearer {id_tok}")))
        .respond_with(ok(profile(false)))
        .expect(1)
        .mount_as_scoped(server)
        .await;
    let cb_url = format!("{redirect_uri}?code=auth-code-1&state={state}");
    let (cb_res, profile_res) = tokio::join!(reqwest::get(&cb_url), api.complete_sso(flow));
    assert_eq!(cb_res.unwrap().status(), 200);
    let user = profile_res.unwrap();
    drop((tok_mock, me_mock));
    assert_eq!(user.masked_phone(), "138****1111");
    assert!(!user.has_password);
    id_tok
}

#[tokio::test]
async fn sso_port_fallback_csrf_rejection_and_access_token_mode() {
    let server = MockServer::start().await;
    let (api, _) = setup(&server);
    let busy = TcpListener::bind("127.0.0.1:0").await.unwrap();
    let busy_port = busy.local_addr().unwrap().port();
    let fallback_port = free_port();
    let res_uri = "https://api.example.com";
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/config"))
        .respond_with(ok(auth_cfg(&server, res_uri, &[busy_port, fallback_port])))
        .mount(&server)
        .await;

    // Wrong CSRF state fails closed immediately.
    let bad_flow = api.prepare_sso(FirstScreen::Register).await.unwrap();
    assert!(bad_flow.auth_url.contains("first_screen=register"));
    assert!(bad_flow.auth_url.contains("resource=https"));
    let redirect = url_param(&bad_flow.auth_url, "redirect_uri");
    assert!(redirect.ends_with(&format!(":{fallback_port}/callback")));
    let (res, err) =
        tokio::join!(reqwest::get(format!("{redirect}?code=c&state=wrong")), api.complete_sso(bad_flow));
    assert_eq!(res.unwrap().status(), 400);
    assert!(matches!(err, Err(ApiError::Input(_))));

    // access_token mode sends resource and uses access_token as Bearer.
    let flow = api.prepare_sso(FirstScreen::SignIn).await.unwrap();
    let state = url_param(&flow.auth_url, "state");
    let nonce = url_param(&flow.auth_url, "nonce");
    let redirect = url_param(&flow.auth_url, "redirect_uri");
    Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .and(body_string_contains("resource=https"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "id_token": fake_jwt(&nonce, "id"),
            "access_token": "jwt-access-1",
            "refresh_token": "rt-access-1"
        })))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/me"))
        .and(header("authorization", "Bearer jwt-access-1"))
        .respond_with(ok(profile(true)))
        .expect(1)
        .mount(&server)
        .await;
    let (cb, user) =
        tokio::join!(reqwest::get(format!("{redirect}?code=ok&state={state}")), api.complete_sso(flow));
    assert_eq!(cb.unwrap().status(), 200);
    assert!(user.unwrap().has_password);
}

#[tokio::test]
async fn nonce_mismatch_is_rejected() {
    let server = MockServer::start().await;
    let (api, _) = setup(&server);
    let port = free_port();
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/config"))
        .respond_with(ok(auth_cfg(&server, "", &[port])))
        .mount(&server)
        .await;
    let flow = api.prepare_sso(FirstScreen::SignIn).await.unwrap();
    let state = url_param(&flow.auth_url, "state");
    let redirect = url_param(&flow.auth_url, "redirect_uri");
    Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .respond_with(ResponseTemplate::new(200).set_body_json(json!({
            "id_token": fake_jwt("wrong-nonce", "x"),
            "refresh_token": "rt"
        })))
        .mount(&server)
        .await;
    let (_, res) =
        tokio::join!(reqwest::get(format!("{redirect}?code=ok&state={state}")), api.complete_sso(flow));
    assert!(matches!(res, Err(ApiError::InvalidData)));
}

#[tokio::test]
async fn legacy_tokens_without_logto_provider_are_cleared_on_restore() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    auth.save_tokens(AuthTokensPayload {
        user_id: "legacy-u".into(),
        refresh_token: "legacy-rt".into(),
        access_token: Some("legacy-at".into()),
    })
    .unwrap();
    assert!(matches!(api.restore().await.unwrap(), Resume::SignedOut));
    assert!(auth.load_tokens(None).unwrap().is_none());
}

#[tokio::test]
async fn concurrent_401_replays_once_with_original_intent_and_rotates_rt() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    let old = login(&server, &api).await;
    let new = fake_jwt("n", "new");
    Mock::given(path("/api/v1/quota/redeem"))
        .and(header("authorization", format!("Bearer {old}")))
        .respond_with(ResponseTemplate::new(401))
        .mount(&server)
        .await;
    Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .and(body_string_contains("grant_type=refresh_token"))
        .and(body_string_contains("refresh_token=refresh-old"))
        .respond_with(
            ResponseTemplate::new(200).set_body_json(json!({"id_token":new,"refresh_token":"refresh-new"})),
        )
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/me"))
        .and(header("authorization", format!("Bearer {new}")))
        .respond_with(ok(profile(false)))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(path("/api/v1/quota/redeem"))
        .and(header("authorization", format!("Bearer {new}")))
        .respond_with(ok(json!({"addedQuota":10,"availableQuota":15})))
        .expect(2)
        .mount(&server)
        .await;
    let (a, b) = tokio::join!(api.redeem("A", "one"), api.redeem("B", "two"));
    assert_eq!(a.unwrap().added_quota, 10);
    assert_eq!(b.unwrap().available_quota, 15);
    for req in server.received_requests().await.unwrap().iter().filter(|r| r.url.path().ends_with("redeem")) {
        assert_eq!(
            req.headers["idempotency-key"],
            if req.body_json::<Value>().unwrap()["code"] == "A" { "one" } else { "two" }
        );
    }
    assert_eq!(auth.load_tokens(None).unwrap().unwrap().refresh_token, "refresh-new");
}

#[tokio::test]
async fn offline_restart_preserves_rotated_rt_and_upgrade_blocks_requests() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    let _ = login(&server, &api).await;
    let api = Api::new(&server.uri(), "windows-x86_64", auth.clone()).unwrap();
    let port = free_port();
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/config"))
        .respond_with(ok(auth_cfg(&server, "", &[port])))
        .mount(&server)
        .await;
    let rotated = fake_jwt("n", "rotated");
    Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .and(body_string_contains("refresh_token=refresh-old"))
        .respond_with(
            ResponseTemplate::new(200)
                .set_body_json(json!({"id_token":rotated,"refresh_token":"refresh-rotated"})),
        )
        .expect(1)
        .mount(&server)
        .await;
    let fail_me = Mock::given(method("GET"))
        .and(path("/api/v1/auth/me"))
        .respond_with(ResponseTemplate::new(503))
        .expect(1)
        .mount_as_scoped(&server)
        .await;
    assert!(matches!(api.restore().await.unwrap(), Resume::Local(id) if id == "u"));
    drop(fail_me);
    // Rotated RT must be persisted even though /auth/me returned 503.
    let saved = auth.load_tokens(None).unwrap().unwrap();
    assert_eq!(saved.refresh_token, "refresh-rotated");
    assert!(saved.access_token.is_none());
    assert!(matches!(api.redeem("code", "key").await, Err(ApiError::Network)));

    Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .and(body_string_contains("refresh_token=refresh-rotated"))
        .respond_with(
            ResponseTemplate::new(200)
                .set_body_json(json!({"id_token":rotated,"refresh_token":"refresh-final"})),
        )
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/me"))
        .respond_with(ResponseTemplate::new(426))
        .expect(1)
        .mount(&server)
        .await;
    assert!(matches!(api.restore().await.unwrap(), Resume::Local(id) if id == "u"));
    assert!(matches!(api.quota().await, Err(ApiError::Upgrade)));
}

#[tokio::test]
async fn revoked_refresh_clears_credentials_and_logout_revokes_token() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    let _ = login(&server, &api).await;
    let api = Api::new(&server.uri(), "windows-x86_64", auth.clone()).unwrap();
    let port = free_port();
    Mock::given(method("GET"))
        .and(path("/api/v1/auth/config"))
        .respond_with(ok(auth_cfg(&server, "", &[port])))
        .mount(&server)
        .await;
    Mock::given(method("POST"))
        .and(path("/oidc/token"))
        .respond_with(ResponseTemplate::new(400).set_body_json(json!({"error":"invalid_grant"})))
        .expect(1)
        .mount(&server)
        .await;
    assert!(matches!(api.restore().await, Err(ApiError::Expired)));
    assert!(auth.load_tokens(None).unwrap().is_none());

    let server2 = MockServer::start().await;
    let (api2, auth2) = setup(&server2);
    let _ = login(&server2, &api2).await;
    Mock::given(method("POST"))
        .and(path("/oidc/token/revocation"))
        .and(body_string_contains("token=refresh-old"))
        .respond_with(ResponseTemplate::new(200))
        .expect(1)
        .mount(&server2)
        .await;
    Mock::given(method("POST"))
        .and(path("/api/v1/auth/logout"))
        .respond_with(ok(json!({"loggedOut":true})))
        .expect(1)
        .mount(&server2)
        .await;
    api2.logout().await.unwrap();
    assert!(auth2.load_tokens(None).unwrap().is_none());
}
