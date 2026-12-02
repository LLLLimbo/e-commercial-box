use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct UpdateCheckResult {
    pub available: bool,
    pub current_version: String,
    pub latest_version: Option<String>,
    pub notes: Option<String>,
    pub is_force: bool,
    pub pub_date: Option<String>,
    pub installed: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
#[serde(rename_all = "camelCase")]
pub struct UpdateProgressEvent {
    pub event: String,
    pub downloaded_bytes: u64,
    pub total_bytes: Option<u64>,
    pub percent: Option<f64>,
}

impl UpdateProgressEvent {
    pub fn started(total_bytes: Option<u64>) -> Self {
        Self {
            event: "started".to_string(),
            downloaded_bytes: 0,
            total_bytes,
            percent: compute_progress_percent(0, total_bytes),
        }
    }

    pub fn progress(downloaded_bytes: u64, total_bytes: Option<u64>) -> Self {
        Self {
            event: "progress".to_string(),
            downloaded_bytes,
            total_bytes,
            percent: compute_progress_percent(downloaded_bytes, total_bytes),
        }
    }

    pub fn finished(total_bytes: u64) -> Self {
        Self {
            event: "finished".to_string(),
            downloaded_bytes: total_bytes,
            total_bytes: Some(total_bytes),
            percent: Some(100.0),
        }
    }
}

pub fn compute_progress_percent(downloaded: u64, total: Option<u64>) -> Option<f64> {
    let total_bytes = total.filter(|&t| t > 0)?;
    let pct = (downloaded as f64 / total_bytes as f64) * 100.0;
    Some(pct.min(100.0))
}

pub fn parse_is_force_flag(raw_json: &serde_json::Value) -> bool {
    raw_json
        .get("isForce")
        .and_then(|v| v.as_bool())
        .unwrap_or(false)
}

#[cfg(feature = "tauri-app")]
pub async fn check_and_install_update(
    app: &tauri::AppHandle,
    auto_install: bool,
) -> crate::error::Result<UpdateCheckResult> {
    use crate::error::ToolboxError;
    use std::sync::atomic::{AtomicU64, Ordering};
    use std::sync::Arc;
    use tauri::Emitter;
    use tauri_plugin_updater::UpdaterExt;

    let current_version = app.package_info().version.to_string();
    let updater = app
        .updater()
        .map_err(|e| ToolboxError::Updater(e.to_string()))?;
    let Some(update) = updater
        .check()
        .await
        .map_err(|e| ToolboxError::Updater(e.to_string()))?
    else {
        return Ok(UpdateCheckResult {
            available: false,
            current_version,
            latest_version: None,
            notes: None,
            is_force: false,
            pub_date: None,
            installed: false,
        });
    };

    let is_force = parse_is_force_flag(&update.raw_json);
    let result = UpdateCheckResult {
        available: true,
        current_version: update.current_version.clone(),
        latest_version: Some(update.version.clone()),
        notes: update.body.clone(),
        is_force,
        pub_date: update.date.map(|d| d.to_string()),
        installed: false,
    };

    if !auto_install {
        return Ok(result);
    }

    let downloaded = Arc::new(AtomicU64::new(0));
    let downloaded_for_chunk = downloaded.clone();
    let app_for_chunk = app.clone();
    let app_for_done = app.clone();
    let downloaded_for_done = downloaded.clone();
    let started_emitted = Arc::new(std::sync::atomic::AtomicBool::new(false));

    update
        .download_and_install(
            move |chunk_len, content_len| {
                if !started_emitted.swap(true, Ordering::SeqCst) {
                    let _ = app_for_chunk
                        .emit("updater://progress", UpdateProgressEvent::started(content_len));
                }
                let total_dl =
                    downloaded_for_chunk.fetch_add(chunk_len as u64, Ordering::SeqCst) + chunk_len as u64;
                let _ = app_for_chunk.emit(
                    "updater://progress",
                    UpdateProgressEvent::progress(total_dl, content_len),
                );
            },
            move || {
                let final_bytes = downloaded_for_done.load(Ordering::SeqCst);
                let _ = app_for_done.emit(
                    "updater://progress",
                    UpdateProgressEvent::finished(final_bytes),
                );
            },
        )
        .await
        .map_err(|e| ToolboxError::Updater(e.to_string()))?;

    Ok(UpdateCheckResult {
        installed: true,
        ..result
    })
}
