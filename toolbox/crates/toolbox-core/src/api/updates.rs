mod verify;
use super::{Api, ApiError, Result, VERSION};
use base64::{Engine, engine::general_purpose::STANDARD};
use minisign_verify::{PublicKey, Signature};
use reqwest::{Method, StatusCode, Url};
use semver::Version;
use serde::Deserialize;
use std::{
    io::{Read, Seek, SeekFrom},
    path::{Path, PathBuf},
    sync::atomic::Ordering,
    time::Duration,
};
use tokio::io::AsyncWriteExt;
pub use verify::verify_update;

pub const UPDATE_KEY: Option<&str> = option_env!("TOOLBOX_UPDATE_PUBLIC_KEY");

#[derive(Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Release {
    pub version: String,
    #[serde(default)]
    pub notes: String,
    #[serde(default)]
    pub is_force: bool,
    signature: String,
    url: String,
}

fn invalid() -> ApiError {
    ApiError::Input("更新包签名、版本或平台不匹配，已保留当前版本。".into())
}

impl Api {
    pub async fn check_update(&self) -> Result<Option<Release>> {
        let path = format!("/app/update/gpui-{}/{VERSION}", self.platform);
        let response = self.request(Method::GET, &path).timeout(Duration::from_secs(20)).send().await?;
        if response.status() == StatusCode::NO_CONTENT {
            return Ok(None);
        }
        let release: Release =
            response.error_for_status()?.json().await.map_err(|_| ApiError::InvalidData)?;
        let parse = |s: &str| Version::parse(s).map_err(|_| ApiError::InvalidData);
        if parse(&release.version)? <= parse(VERSION)? {
            return Ok(None);
        }
        if release.is_force {
            self.blocked.store(true, Ordering::Release);
        }
        Ok(Some(release))
    }

    pub async fn download_update(&self, release: &Release, dir: &Path) -> Result<PathBuf> {
        let key = UPDATE_KEY.filter(|v| !v.is_empty()).ok_or_else(|| {
            ApiError::Input("此版本尚未配置原生更新公钥，请联系售后获取正式安装包。".into())
        })?;
        let ext = match self.platform.as_str() {
            "windows-x86_64" => ".exe",
            "macos-aarch64" | "macos-x86_64" => ".pkg",
            _ => return Err(invalid()),
        };
        let url = Url::parse(&release.url).map_err(|_| invalid())?;
        if url.scheme() != "https" || !url.path().to_lowercase().ends_with(ext) {
            return Err(invalid());
        }
        let mut response =
            self.client.get(url).timeout(Duration::from_secs(600)).send().await?.error_for_status()?;
        if response.status() != StatusCode::OK {
            return Err(invalid());
        }
        tokio::fs::create_dir_all(dir).await?;
        let tmp = tempfile::Builder::new().prefix("desktop-").suffix(ext).tempfile_in(dir)?;
        let (file, path) = tmp.into_parts();
        let mut out = tokio::fs::File::from_std(file);
        let mut size = 0;
        while let Some(chunk) = response.chunk().await? {
            size += chunk.len();
            if size > 512 * 1024 * 1024 {
                return Err(invalid());
            }
            out.write_all(&chunk).await?;
        }
        out.flush().await?;
        let mut file = out.into_std().await;
        let platform = self.platform.clone();
        let release = release.clone();
        tokio::task::spawn_blocking(move || {
            file.seek(SeekFrom::Start(0))?;
            verify_update(key, &release.signature, &platform, &release.version, file)?;
            path.keep().map_err(|e| ApiError::from(e.error))
        })
        .await?
    }
}
