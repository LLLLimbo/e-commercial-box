use image::{ImageBuffer, ImageFormat, Rgba};
use ozon_toolbox_lib::cache_manager::CacheManager;
use ozon_toolbox_lib::db::Database;
use ozon_toolbox_lib::error::ToolboxError;
use ozon_toolbox_lib::models::{CacheCleanupMode, CacheResolveResult, CacheStoreRequest};
use sha2::{Digest, Sha256};
use std::io::Cursor;
use std::path::Path;
use std::sync::Arc;
use tempfile::tempdir;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;

fn make_test_png(width: u32, height: u32) -> Vec<u8> {
    let img = ImageBuffer::from_fn(width, height, |x, y| {
        Rgba([(x % 255) as u8, (y % 255) as u8, 180, 255])
    });
    let mut buf = Cursor::new(Vec::new());
    image::DynamicImage::ImageRgba8(img)
        .write_to(&mut buf, ImageFormat::Png)
        .expect("encode png");
    buf.into_inner()
}

fn sha256_hex(bytes: &[u8]) -> String {
    hex::encode(Sha256::digest(bytes))
}

async fn spawn_image_server(payload: Vec<u8>, content_type: &'static str) -> String {
    let listener = TcpListener::bind("127.0.0.1:0").await.expect("bind");
    let addr = listener.local_addr().expect("local addr");
    tokio::spawn(async move {
        while let Ok((mut stream, _)) = listener.accept().await {
            let data = payload.clone();
            tokio::spawn(async move {
                let mut req_buf = [0u8; 1024];
                let _ = stream.read(&mut req_buf).await;
                let header = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: {content_type}\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
                    data.len()
                );
                let _ = stream.write_all(header.as_bytes()).await;
                let _ = stream.write_all(&data).await;
                let _ = stream.shutdown().await;
            });
        }
    });
    format!("http://{addr}/asset.png")
}

#[tokio::test]
async fn store_from_url_downloads_verifies_sha256_and_generates_320px_thumbnail() {
    let tmp = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(tmp.path().join("cache.db")).expect("db"));
    let cache_dir = tmp.path().join("cache");
    let manager = CacheManager::new(db.clone(), cache_dir.clone()).expect("manager");

    let png_bytes = make_test_png(600, 800);
    let expected_sha = sha256_hex(&png_bytes);
    let url = spawn_image_server(png_bytes.clone(), "image/png").await;

    let future_exp = chrono::Utc::now().timestamp() + 7 * 86_400;
    let stored = manager
        .store_from_url(CacheStoreRequest {
            user_id: "user-1".to_string(),
            project_id: "proj-1".to_string(),
            asset_id: "asset-1".to_string(),
            url: url.clone(),
            expected_sha256: Some(expected_sha.clone()),
            mime_type: Some("image/png".to_string()),
            cloud_expires_at: future_exp,
        })
        .await
        .expect("store from url");

    assert_eq!(stored.sha256, expected_sha);
    assert_eq!(stored.file_size, png_bytes.len() as i64);
    assert!(Path::new(&stored.local_abs_path).exists());
    assert!(Path::new(&stored.thumb_abs_path).exists());

    // Thumbnail width must be 320px and preserve 3:4 aspect ratio (427px height)
    let thumb_img = image::open(&stored.thumb_abs_path).expect("open thumb");
    assert_eq!(thumb_img.width(), 320);
    assert_eq!(thumb_img.height(), 427);

    // Resolve hit for user-1, miss for user-2
    let hit = manager
        .resolve_asset("user-1", "asset-1")
        .expect("resolve u1");
    assert!(matches!(hit, CacheResolveResult::Hit { .. }));

    let miss_u2 = manager
        .resolve_asset("user-2", "asset-1")
        .expect("resolve u2");
    assert!(matches!(miss_u2, CacheResolveResult::Miss { .. }));

    // SHA256 mismatch rejects and does not persist
    let err = manager
        .store_from_url(CacheStoreRequest {
            user_id: "user-1".to_string(),
            project_id: "proj-1".to_string(),
            asset_id: "asset-bad".to_string(),
            url,
            expected_sha256: Some("0".repeat(64)),
            mime_type: Some("image/png".to_string()),
            cloud_expires_at: future_exp,
        })
        .await
        .expect_err("must reject mismatch");
    assert!(matches!(err, ToolboxError::IntegrityMismatch { .. }));
    assert!(matches!(
        manager.resolve_asset("user-1", "asset-bad").expect("resolve"),
        CacheResolveResult::Miss { .. }
    ));
}

#[tokio::test]
async fn resolve_asset_returns_miss_when_disk_file_removed() {
    let tmp = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(tmp.path().join("miss.db")).expect("db"));
    let manager = CacheManager::new(db, tmp.path().join("cache")).expect("manager");

    let png_bytes = make_test_png(300, 400);
    let url = spawn_image_server(png_bytes, "image/png").await;
    let stored = manager
        .store_from_url(CacheStoreRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            asset_id: "a1".to_string(),
            url,
            expected_sha256: None,
            mime_type: None,
            cloud_expires_at: chrono::Utc::now().timestamp() + 3600,
        })
        .await
        .expect("store");

    std::fs::remove_file(&stored.local_abs_path).expect("delete cached file");
    let res = manager.resolve_asset("u1", "a1").expect("resolve");
    assert!(matches!(res, CacheResolveResult::Miss { .. }));
}

#[tokio::test]
async fn change_dir_and_cleanup_modes_work_safely() {
    let tmp = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(tmp.path().join("ops.db")).expect("db"));
    let dir_a = tmp.path().join("cache_a");
    let dir_b = tmp.path().join("cache_b");
    let manager = CacheManager::new(db.clone(), dir_a.clone()).expect("manager");

    let png_bytes = make_test_png(600, 800);
    let url = spawn_image_server(png_bytes.clone(), "image/png").await;
    let now = chrono::Utc::now().timestamp();

    // One asset within 7d (redownloadable), one already expired (>7d old)
    let active_res = manager
        .store_from_url(CacheStoreRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            asset_id: "active-asset".to_string(),
            url: url.clone(),
            expected_sha256: None,
            mime_type: Some("image/png".to_string()),
            cloud_expires_at: now + 86_400,
        })
        .await
        .expect("store active");

    let expired_res = manager
        .store_from_url(CacheStoreRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            asset_id: "expired-asset".to_string(),
            url,
            expected_sha256: None,
            mime_type: Some("image/png".to_string()),
            cloud_expires_at: now - 10,
        })
        .await
        .expect("store expired");

    let stats_before = manager.get_stats("u1", Some(now)).expect("stats");
    assert_eq!(stats_before.total_count, 2);
    assert_eq!(stats_before.redownloadable_count, 1);
    assert_eq!(stats_before.expired_only_count, 1);
    assert_eq!(stats_before.total_bytes, (png_bytes.len() * 2) as u64);

    // Migrate cache directory from dir_a -> dir_b
    let moved = manager
        .change_dir(dir_b.to_string_lossy().as_ref())
        .expect("change dir");
    assert_eq!(moved.migrated_files, 4); // 2 originals + 2 thumbs
    assert!(!Path::new(&active_res.local_abs_path).exists());
    assert!(!Path::new(&expired_res.local_abs_path).exists());

    let resolved_after_move = manager
        .resolve_asset("u1", "active-asset")
        .expect("resolve after move");
    match resolved_after_move {
        CacheResolveResult::Hit { asset } => {
            assert!(Path::new(&asset.local_abs_path).starts_with(&dir_b));
            assert!(Path::new(&asset.local_abs_path).exists());
        }
        CacheResolveResult::Miss { .. } => panic!("expected hit after migration"),
    }

    // Cleanup only redownloadable (within 7d) -> keeps expired-asset!
    let clean_7d = manager
        .cleanup("u1", CacheCleanupMode::Redownloadable7d, Some(now))
        .expect("cleanup 7d");
    assert_eq!(clean_7d.deleted_count, 1);
    assert_eq!(clean_7d.freed_bytes, png_bytes.len() as u64);
    assert!(matches!(
        manager.resolve_asset("u1", "active-asset").expect("res"),
        CacheResolveResult::Miss { .. }
    ));
    assert!(matches!(
        manager.resolve_asset("u1", "expired-asset").expect("res"),
        CacheResolveResult::Hit { .. }
    ));

    // Cleanup all -> removes remaining expired asset
    let clean_all = manager
        .cleanup("u1", CacheCleanupMode::All, Some(now))
        .expect("cleanup all");
    assert_eq!(clean_all.deleted_count, 1);
    assert_eq!(clean_all.freed_bytes, png_bytes.len() as u64);
    assert!(matches!(
        manager.resolve_asset("u1", "expired-asset").expect("res"),
        CacheResolveResult::Miss { .. }
    ));
}
