use serde_json::{Value, json};
use std::sync::Arc;
use toolbox_core::{
    api::{Api, ApiError, Resume, VERSION},
    auth_store::{AuthStore, InMemorySecretBackend},
    db::Database,
};
use wiremock::matchers::{body_partial_json, header, method, path};
use wiremock::{Mock, MockServer, ResponseTemplate};

fn ok(data: Value) -> ResponseTemplate {
    ResponseTemplate::new(200).set_body_json(json!({"code":"OK","data":data}))
}
fn session(token: &str) -> Value {
    json!({"user":{"id":"u","phone":"13800001111","availableQuota":5,"frozenQuota":0,"totalGenerated":0},
        "accessToken":token,"refreshToken":format!("refresh-{token}")})
}

pub fn setup(server: &MockServer) -> (Api, Arc<AuthStore>) {
    let db = Arc::new(Database::open(":memory:").unwrap());
    let auth = Arc::new(AuthStore::with_backend(db, Arc::new(InMemorySecretBackend::default())));
    (Api::new(&server.uri(), "windows-x86_64", auth.clone()).unwrap(), auth)
}

async fn login(server: &MockServer, api: &Api) {
    Mock::given(method("POST"))
        .and(path("/api/v1/auth/login"))
        .and(header("X-Client-Version", VERSION))
        .and(header("X-Client-Platform", "windows-x86_64"))
        .and(header("X-Client-Channel", "gpui"))
        .and(body_partial_json(json!({"platform":"windows","appVersion":VERSION})))
        .respond_with(ok(session("old")))
        .expect(1)
        .mount(server)
        .await;
    let user = api.login("13800001111", "password", None).await.unwrap();
    assert_eq!(user.masked_phone(), "138****1111");
}

#[tokio::test]
async fn concurrent_401_replays_once_with_original_intent_and_rotates_stored_token() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    login(&server, &api).await;
    Mock::given(path("/api/v1/quota/redeem"))
        .and(header("authorization", "Bearer old"))
        .respond_with(ResponseTemplate::new(401))
        .mount(&server)
        .await;
    Mock::given(path("/api/v1/auth/refresh"))
        .and(body_partial_json(json!({"refreshToken":"refresh-old"})))
        .respond_with(ok(session("new")))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(path("/api/v1/quota/redeem"))
        .and(header("authorization", "Bearer new"))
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
async fn restore_uses_refresh_and_upgrade_blocks_subsequent_cloud_requests() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    login(&server, &api).await;
    Mock::given(path("/api/v1/auth/refresh"))
        .respond_with(ok(session("restored")))
        .expect(1)
        .mount(&server)
        .await;
    let api = Api::new(&server.uri(), "windows-x86_64", auth).unwrap();
    assert!(matches!(api.restore().await.unwrap(), Resume::Online(profile) if profile.id == "u"));
    Mock::given(path("/api/v1/quota/summary"))
        .and(header("authorization", "Bearer restored"))
        .respond_with(ResponseTemplate::new(426))
        .expect(1)
        .mount(&server)
        .await;
    assert!(matches!(api.quota().await, Err(ApiError::Upgrade)));
    assert!(matches!(api.redeem("code", "key").await, Err(ApiError::Upgrade)));
    assert_eq!(server.received_requests().await.unwrap().len(), 3);
}

#[tokio::test]
async fn api_errors_never_show_internal_text_or_implicitly_resubmit() {
    let server = MockServer::start().await;
    let (api, _) = setup(&server);
    login(&server, &api).await;
    Mock::given(path("/api/v1/projects/p/runs"))
        .and(header("idempotency-key", "intent"))
        .respond_with(
            ResponseTemplate::new(503)
                .set_body_json(json!({"code":"SERVICE_UNAVAILABLE","message":"secret internals"})),
        )
        .expect(1)
        .mount(&server)
        .await;
    let error = api.start_run("p", "intent").await.unwrap_err();
    assert!(!error.to_string().contains("secret"));
    assert!(error.uncertain());
}

#[tokio::test]
async fn unauthorized_refresh_clears_only_expired_credentials() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    login(&server, &api).await;
    Mock::given(path("/api/v1/quota/summary")).respond_with(ResponseTemplate::new(401)).mount(&server).await;
    Mock::given(path("/api/v1/auth/refresh"))
        .respond_with(ResponseTemplate::new(401))
        .expect(1)
        .mount(&server)
        .await;
    assert!(matches!(api.quota().await, Err(ApiError::Expired)));
    assert!(auth.load_tokens(None).unwrap().is_none());
}

#[tokio::test]
async fn partial_import_streams_exact_file_to_storage_without_credentials_and_patches_asset_ids() {
    use toolbox_core::project::{Draft, FILE_LIMIT, TOTAL_LIMIT};
    let dir = tempfile::tempdir().unwrap();
    let path1 = dir.path().join("耳机.png");
    let bad = dir.path().join("损坏.jpg");
    let large = dir.path().join("large.png");
    image::RgbaImage::new(12, 16).save(&path1).unwrap();
    std::fs::write(&bad, "hello").unwrap();
    std::fs::File::create(&large).unwrap().set_len(FILE_LIMIT + 1).unwrap();
    let mut draft = Draft::default();
    let errors = draft.import(vec![bad, large, path1.clone()]);
    assert_eq!(errors.len(), 2);
    assert!(errors[0].contains("损坏.jpg") && errors[1].contains("20 MB"));
    assert_eq!(draft.sources.len(), 1);
    let mut full = Draft { sources: draft.sources.clone(), ..Draft::default() };
    full.sources[0].bytes = TOTAL_LIMIT;
    assert_eq!(full.import(vec![path1.clone()]).len(), 1);

    let server = MockServer::start().await;
    let (api, _) = setup(&server);
    login(&server, &api).await;
    Mock::given(method("POST"))
        .and(path("/api/v1/projects"))
        .respond_with(ok(json!({"id":"p"})))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(path("/api/v1/projects/p/assets/presign-upload"))
        .and(body_partial_json(json!({"kind":"source_main","sortOrder":0,"mimeType":"image/png"})))
        .respond_with(ok(
            json!({"assetId":"a","objectKey":"key","uploadUrl":format!("{}/storage",server.uri()),
            "headers":{"X-Test":"signed","Content-Type":"image/png"}}),
        ))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(path("/storage"))
        .and(method("PUT"))
        .and(header("X-Test", "signed"))
        .respond_with(ResponseTemplate::new(200))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(path("/api/v1/projects/p/assets/confirm"))
        .and(body_partial_json(json!({"assetId":"a","objectKey":"key","kind":"source_main"})))
        .respond_with(ok(json!({"id":"a","kind":"source_main"})))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(method("PATCH"))
        .and(path("/api/v1/projects/p"))
        .and(body_partial_json(json!({"ozonReferences":[{"assetId":"a","role":"same_product"}]})))
        .respond_with(ok(json!({"id":"p"})))
        .expect(2)
        .mount(&server)
        .await;
    for _ in 0..2 {
        api.prepare(&mut draft, |_| Ok(())).await.unwrap();
    }
    assert_eq!(draft.sources[0].reference.asset_id, "a");
    let requests = server.received_requests().await.unwrap();
    let put = requests.iter().find(|r| r.url.path() == "/storage").unwrap();
    assert!(!put.headers.contains_key("authorization"));
    assert!(!put.headers.contains_key("x-client-platform"));
    assert!(!put.headers.contains_key("x-client-channel"));
    assert_eq!(put.body, std::fs::read(&path1).unwrap());
}

#[tokio::test]
async fn events_reconcile_using_read_only_snapshots_without_duplicate_generation() {
    let server = MockServer::start().await;
    let (api, _) = setup(&server);
    login(&server, &api).await;
    let mut data = json!({"id":"r","projectId":"p","runType":"create","status":"RUNNING","updatedAt":"2026-12-21T00:00:00Z"});
    let sse = format!(
        "event: snapshot\ndata: {data}\n\nevent: image_ready\ndata: {{}}\n\nevent: run_completed\ndata: {{}}\n\n"
    );
    Mock::given(path("/api/v1/projects/p/runs/r/events"))
        .and(header("accept", "text/event-stream"))
        .respond_with(ResponseTemplate::new(200).set_body_raw(sse, "text/event-stream"))
        .expect(1)
        .mount(&server)
        .await;
    data["status"] = json!("COMPLETED");
    data["updatedAt"] = json!("2026-12-21T00:00:02Z");
    Mock::given(method("GET"))
        .and(path("/api/v1/projects/p/runs/r"))
        .respond_with(ok(data))
        .expect(1)
        .mount(&server)
        .await;
    let (tx, mut rx) = tokio::sync::mpsc::channel(4);
    tokio::time::timeout(std::time::Duration::from_secs(3), api.watch_run("p", "r", tx))
        .await
        .unwrap()
        .unwrap();
    assert!(rx.recv().await.unwrap().status.active());
    assert!(!rx.recv().await.unwrap().status.active());
    assert!(rx.recv().await.is_none());
}

#[tokio::test]
async fn offline_restart_opens_only_the_saved_account_until_refresh_succeeds() {
    let server = MockServer::start().await;
    let (api, auth) = setup(&server);
    assert!(matches!(api.restore().await.unwrap(), Resume::SignedOut));
    login(&server, &api).await;
    let api = Api::new(&server.uri(), "windows-x86_64", auth.clone()).unwrap();
    Mock::given(path("/api/v1/auth/refresh"))
        .respond_with(ResponseTemplate::new(503))
        .up_to_n_times(1)
        .mount(&server)
        .await;
    assert!(matches!(api.restore().await.unwrap(), Resume::Local(id) if id=="u"));
    assert!(matches!(api.redeem("code", "key").await, Err(ApiError::Network)));
    assert_eq!(server.received_requests().await.unwrap().len(), 2);
    Mock::given(path("/api/v1/auth/refresh")).respond_with(ok(session("online"))).mount(&server).await;
    assert!(matches!(api.restore().await.unwrap(),Resume::Online(user) if user.id=="u"));
    assert_eq!(auth.load_tokens(None).unwrap().unwrap().refresh_token, "refresh-online");
}

#[tokio::test]
async fn blocked_version_keeps_cached_account_but_revoked_refresh_never_does() {
    for status in [426, 401, 403] {
        let server = MockServer::start().await;
        let (api, auth) = setup(&server);
        login(&server, &api).await;
        let api = Api::new(&server.uri(), "windows-x86_64", auth.clone()).unwrap();
        Mock::given(path("/api/v1/auth/refresh"))
            .respond_with(ResponseTemplate::new(status))
            .mount(&server)
            .await;
        let result = api.restore().await;
        if status == 426 {
            assert!(matches!(result,Ok(Resume::Local(id)) if id=="u"));
            assert!(matches!(api.quota().await, Err(ApiError::Upgrade)));
        } else {
            assert!(matches!(result, Err(ApiError::Expired)));
            assert!(auth.load_tokens(None).unwrap().is_none());
        }
        assert_eq!(server.received_requests().await.unwrap().len(), 2);
    }
}
