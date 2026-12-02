use ozon_toolbox_lib::cache_manager::{parse_ozon_asset_uri, AssetRequestKind};
use ozon_toolbox_lib::updater::{compute_progress_percent, parse_is_force_flag, UpdateProgressEvent};

#[test]
fn updater_progress_and_force_flag_parsing() {
    assert_eq!(compute_progress_percent(50, Some(200)), Some(25.0));
    assert_eq!(compute_progress_percent(250, Some(200)), Some(100.0));
    assert_eq!(compute_progress_percent(50, Some(0)), None);
    assert_eq!(compute_progress_percent(50, None), None);

    let json_force = serde_json::json!({ "version": "1.0.1", "isForce": true });
    let json_opt = serde_json::json!({ "version": "1.0.1", "isForce": false });
    let json_missing = serde_json::json!({ "version": "1.0.1" });

    assert!(parse_is_force_flag(&json_force));
    assert!(!parse_is_force_flag(&json_opt));
    assert!(!parse_is_force_flag(&json_missing));

    let evt = UpdateProgressEvent::progress(1024, Some(2048));
    assert_eq!(evt.event, "progress");
    assert_eq!(evt.percent, Some(50.0));
}

#[test]
fn custom_asset_protocol_uri_parser_validates_segments_and_blocks_traversal() {
    let parsed = parse_ozon_asset_uri("ozonasset://localhost/user-123/asset-456")
        .expect("valid original");
    assert_eq!(parsed.user_id, "user-123");
    assert_eq!(parsed.asset_id, "asset-456");
    assert_eq!(parsed.kind, AssetRequestKind::Original);

    let parsed_thumb = parse_ozon_asset_uri("ozonasset://localhost/user-123/asset-456?thumb=1")
        .expect("valid thumb");
    assert_eq!(parsed_thumb.kind, AssetRequestKind::Thumbnail);

    assert!(parse_ozon_asset_uri("ozonasset://localhost/../etc/passwd").is_err());
    assert!(parse_ozon_asset_uri("ozonasset://localhost/user-123/a\\b").is_err());
    assert!(parse_ozon_asset_uri("ozonasset://localhost/only-one").is_err());
}
