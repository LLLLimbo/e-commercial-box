use serde_json::json;
use std::sync::Arc;
use toolbox_core::{
    api::{Api, VERSION, verify_update},
    auth_store::{AuthStore, InMemorySecretBackend},
    db::Database,
};
use wiremock::{Mock, MockServer, ResponseTemplate, matchers::path};

const KEY: &str = "dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXkgN0RFOTg5NUJEODQ0N0ZBOQpSV1NwZjBUWVc0bnBmYXQwYWxMVThHTjVZaVNVK05qbVpzN0R3TTAxSnRWZmQ3djdPdDg5MG01Lwo=";
const SIG: &str = "dW50cnVzdGVkIGNvbW1lbnQ6IHNpZ25hdHVyZSBmcm9tIG1pbmlzaWduIHNlY3JldCBrZXkKUlVTcGYwVFlXNG5wZmR2dENqNVB0SEpsQ3dqcWtVUWVERjVQMDl2ajNQZ2lFMjB3bU9mSVB1MW1lMGJkdVlyTDVKK1RvYVZ0bkhNajZySVpMSmZrUWlLanlVTWppK1FFUkFnPQp0cnVzdGVkIGNvbW1lbnQ6IHRvb2xib3gtZGVza3RvcCB3aW5kb3dzLXg4Nl82NCAxLjIuMAp5a0Y4S2pXVHc2Wnd5MElwdDdwd2U4ZzhqOE9SUVhDMVJrT24rZkNDQnF5bDRjdnlhMEVPSlpZcG84eElvb0JPOUlnYlkrZTRjZStnbEtQY0RlWUxBQT09Cg==";

#[test]
fn accepts_signed_sample_only_for_the_expected_bytes_platform_and_version() {
    let sample = b"native installer fixture";
    let verify =
        |platform: &str, version: &str, data: &[u8]| verify_update(KEY, SIG, platform, version, data);
    assert!(verify("windows-x86_64", "1.2.0", sample).is_ok());
    assert!(verify("windows-x86_64", "1.2.0", b"changed").is_err());
    assert!(verify("windows-x86_64", "1.1.9", sample).is_err());
    assert!(verify("macos-aarch64", "1.2.0", sample).is_err());
    assert!(verify_update(KEY, "invalid", "windows-x86_64", "1.2.0", &sample[..]).is_err());
}

#[tokio::test]
async fn handles_204_raw_json_and_minimum_version_gate() {
    let server = MockServer::start().await;
    let auth = AuthStore::with_backend(
        Arc::new(Database::open(":memory:").unwrap()),
        Arc::new(InMemorySecretBackend::default()),
    );
    let api = Api::new(&server.uri(), "macos-aarch64", Arc::new(auth)).unwrap();
    let route = format!("/api/v1/app/update/gpui-macos-aarch64/{VERSION}");
    Mock::given(path(route.clone()))
        .respond_with(ResponseTemplate::new(204))
        .up_to_n_times(1)
        .mount(&server)
        .await;
    assert!(api.check_update().await.unwrap().is_none());
    let update = json!({"version":"99.0.0","isForce":true,"url":"https://example.org/asset.pkg","signature":SIG,"notes":"改进"});
    Mock::given(path(route))
        .respond_with(ResponseTemplate::new(200).set_body_json(update))
        .mount(&server)
        .await;
    assert!(api.check_update().await.unwrap().unwrap().is_force);
    assert!(api.blocked());
}
