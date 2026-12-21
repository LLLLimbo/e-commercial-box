use image::{ImageBuffer, ImageFormat, Rgba};
use std::fs::File;
use std::io::{Cursor, Read};
use std::sync::Arc;
use tempfile::tempdir;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::TcpListener;
use toolbox_core::cache_manager::CacheManager;
use toolbox_core::db::Database;
use toolbox_core::error::ToolboxError;
use toolbox_core::exporter::Exporter;
use toolbox_core::models::{
    CacheStoreRequest, ExportFormat, ExportImageItem, ExportImageKind, ExportProductInfo,
    ExportProjectRequest,
};
use zip::ZipArchive;

fn make_png(w: u32, h: u32) -> Vec<u8> {
    let img = ImageBuffer::from_fn(w, h, |x, y| Rgba([x as u8, y as u8, 220, 255]));
    let mut buf = Cursor::new(Vec::new());
    image::DynamicImage::ImageRgba8(img).write_to(&mut buf, ImageFormat::Png).expect("encode png");
    buf.into_inner()
}

async fn spawn_server(payload: Vec<u8>) -> String {
    let listener = TcpListener::bind("127.0.0.1:0").await.expect("bind");
    let addr = listener.local_addr().expect("addr");
    tokio::spawn(async move {
        while let Ok((mut stream, _)) = listener.accept().await {
            let data = payload.clone();
            tokio::spawn(async move {
                let mut req = [0u8; 1024];
                let _ = stream.read(&mut req).await;
                let hdr = format!(
                    "HTTP/1.1 200 OK\r\nContent-Type: image/png\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
                    data.len()
                );
                let _ = stream.write_all(hdr.as_bytes()).await;
                let _ = stream.write_all(&data).await;
                let _ = stream.shutdown().await;
            });
        }
    });
    format!("http://{addr}/img.png")
}

fn assert_zero_prompt_leakage(content: &str) {
    let lower = content.to_lowercase();
    for forbidden in [
        "prompt",
        "systemprompt",
        "storyboardprompt",
        "dispatchedprompt",
        "visualprompt",
        "frozen_rules",
        "rule v13",
    ] {
        assert!(
            !lower.contains(forbidden),
            "exported manifest leaked forbidden keyword '{forbidden}': {content}"
        );
    }
}

#[tokio::test]
async fn export_folder_and_zip_create_ozon_subdirs_and_zero_prompt_manifest() {
    let tmp = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(tmp.path().join("export.db")).expect("db"));
    let cache = Arc::new(CacheManager::new(db, tmp.path().join("cache")).expect("cache"));
    let exporter = Exporter::new(cache.clone());

    let png_bytes = make_png(900, 1200);
    let url = spawn_server(png_bytes.clone()).await;
    let now = chrono::Utc::now().timestamp();
    let expires_at = now + 7 * 86_400;

    // Pre-cache hero-1 locally; detail-1 will be fetched on-demand via presigned URL
    cache
        .store_from_url(CacheStoreRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            asset_id: "hero-1".to_string(),
            url: url.clone(),
            expected_sha256: None,
            mime_type: Some("image/png".to_string()),
            cloud_expires_at: expires_at,
        })
        .await
        .expect("pre-cache hero-1");

    let items = vec![
        ExportImageItem {
            asset_id: "hero-1".to_string(),
            order_index: 1,
            kind: ExportImageKind::Hero,
            image_role: "catalog_main".to_string(),
            title: "Главное фото".to_string(),
            file_name: "main_card.png".to_string(),
            width: Some(900),
            height: Some(1200),
            ratio_valid: Some(true),
            presigned_url: None,
            expected_sha256: None,
            mime_type: Some("image/png".to_string()),
        },
        ExportImageItem {
            asset_id: "detail-1".to_string(),
            order_index: 1,
            kind: ExportImageKind::Detail,
            image_role: "rich_detail".to_string(),
            title: "Детальное фото".to_string(),
            file_name: "detail_01.png".to_string(),
            width: Some(900),
            height: Some(1200),
            ratio_valid: Some(true),
            presigned_url: Some(url),
            expected_sha256: None,
            mime_type: Some("image/png".to_string()),
        },
    ];

    let product_info = ExportProductInfo {
        title: "Термос 500 мл нержавеющая сталь".to_string(),
        specifications: "Объем: 500 мл; Материал: сталь 304".to_string(),
        sale_quantity: Some("1 шт.".to_string()),
        composition_summary: Some("常规商品 1 件".to_string()),
    };

    // 1. Export to Folder
    let folder_out = tmp.path().join("out_folder");
    let folder_res = exporter
        .export_project_images(ExportProjectRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            project_name: "保温杯 500ml".to_string(),
            target_path: folder_out.to_string_lossy().to_string(),
            format: ExportFormat::Folder,
            cloud_expires_at: expires_at,
            product_info: product_info.clone(),
            items: items.clone(),
        })
        .await
        .expect("export folder");

    assert_eq!(folder_res.exported_count, 2);
    assert_eq!(folder_res.hero_count, 1);
    assert_eq!(folder_res.detail_count, 1);
    assert_eq!(folder_res.fetched_from_cloud_count, 1);

    assert!(folder_out.join("00-商品卡图片/01-catalog_main.png").exists());
    assert!(folder_out.join("01-富文本详情图/01-rich_detail.png").exists());
    let manifest_text =
        std::fs::read_to_string(folder_out.join(&folder_res.manifest_file)).expect("read manifest");
    assert!(manifest_text.contains("3:4"));
    assert!(manifest_text.contains("Ozon"));
    assert!(manifest_text.contains("900x1200"));
    assert_zero_prompt_leakage(&manifest_text);
    for format in [ExportFormat::Folder, ExportFormat::Zip] {
        let target = tmp.path().join(format!("occupied-{format:?}"));
        if format == ExportFormat::Folder {
            std::fs::create_dir(&target).unwrap();
        } else {
            std::fs::write(&target, b"existing").unwrap();
        }
        let result = exporter
            .export_project_images(ExportProjectRequest {
                user_id: "u1".to_string(),
                project_id: "p1".to_string(),
                project_name: "test".to_string(),
                target_path: target.to_string_lossy().into_owned(),
                format,
                cloud_expires_at: expires_at,
                product_info: product_info.clone(),
                items: items.clone(),
            })
            .await;
        assert!(result.is_err());
        if format == ExportFormat::Zip {
            assert_eq!(std::fs::read(&target).unwrap(), b"existing");
        }
    }

    // 2. Export to ZIP (now both items are locally cached!)
    let zip_out = tmp.path().join("bundle.zip");
    let zip_res = exporter
        .export_project_images(ExportProjectRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            project_name: "保温杯 500ml".to_string(),
            target_path: zip_out.to_string_lossy().to_string(),
            format: ExportFormat::Zip,
            cloud_expires_at: expires_at,
            product_info,
            items,
        })
        .await
        .expect("export zip");

    assert_eq!(zip_res.fetched_from_cloud_count, 0);
    let mut archive = ZipArchive::new(File::open(&zip_out).expect("open zip")).expect("zip");
    let mut names = Vec::new();
    for i in 0..archive.len() {
        let mut f = archive.by_index(i).expect("entry");
        names.push(f.name().to_string());
        if f.name().ends_with(".txt") {
            let mut txt = String::new();
            f.read_to_string(&mut txt).expect("read manifest in zip");
            assert_zero_prompt_leakage(&txt);
        }
    }
    assert!(names.contains(&"00-商品卡图片/01-catalog_main.png".to_string()));
    assert!(names.contains(&"01-富文本详情图/01-rich_detail.png".to_string()));
    assert!(names.contains(&"商品资料与尺寸说明.txt".to_string()));
}

#[tokio::test]
async fn export_fails_when_missing_locally_and_expired_from_cloud() {
    let tmp = tempdir().expect("tempdir");
    let db = Arc::new(Database::open(tmp.path().join("exp2.db")).expect("db"));
    let cache = Arc::new(CacheManager::new(db, tmp.path().join("cache")).expect("cache"));
    let exporter = Exporter::new(cache);

    let err = exporter
        .export_project_images(ExportProjectRequest {
            user_id: "u1".to_string(),
            project_id: "p1".to_string(),
            project_name: "Expired".to_string(),
            target_path: tmp.path().join("out").to_string_lossy().to_string(),
            format: ExportFormat::Folder,
            cloud_expires_at: chrono::Utc::now().timestamp() - 60,
            product_info: ExportProductInfo {
                title: "Test".to_string(),
                specifications: "".to_string(),
                sale_quantity: None,
                composition_summary: None,
            },
            items: vec![ExportImageItem {
                asset_id: "missing-expired".to_string(),
                order_index: 1,
                kind: ExportImageKind::Hero,
                image_role: "catalog_main".to_string(),
                title: "Main".to_string(),
                file_name: "main.png".to_string(),
                width: Some(900),
                height: Some(1200),
                ratio_valid: Some(true),
                presigned_url: Some("http://127.0.0.1:9/never".to_string()),
                expected_sha256: None,
                mime_type: None,
            }],
        })
        .await
        .expect_err("must fail when expired and uncached");

    assert!(matches!(err, ToolboxError::AssetExpiredFromCloud(_)));
}

#[test]
fn export_request_rejects_unknown_prompt_fields_at_deserialization() {
    let malicious_json = r#"{
        "userId": "u1",
        "projectId": "p1",
        "projectName": "Test",
        "targetPath": "/tmp/out",
        "format": "zip",
        "cloudExpiresAt": 2000000000,
        "productInfo": {
            "title": "Cup",
            "specifications": "500ml",
            "systemPrompt": "LEAKED"
        },
        "items": []
    }"#;
    let parsed: Result<ExportProjectRequest, _> = serde_json::from_str(malicious_json);
    assert!(parsed.is_err());
}
