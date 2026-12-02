use crate::auth_store::AuthStore;
use crate::cache_manager::CacheManager;
use crate::db::Database;
use crate::exporter::Exporter;
use std::sync::Arc;

pub struct AppState {
    pub db: Arc<Database>,
    pub auth_store: Arc<AuthStore>,
    pub cache_manager: Arc<CacheManager>,
    pub exporter: Arc<Exporter>,
}

#[cfg(feature = "tauri-app")]
mod tauri_commands {
    use super::AppState;
    use crate::error::CommandError;
    use crate::models::{
        AuthTokensPayload, CacheChangeDirResult, CacheCleanupMode, CacheCleanupResult,
        CacheResolveResult, CacheStats, CacheStoreRequest, CachedAssetResult, ExportProjectRequest,
        ExportResult, LocalSettingEntry, ProjectMirrorRecord, ReadAnnouncementRecord,
    };
    use crate::updater::{check_and_install_update, UpdateCheckResult};
    use chrono::Utc;
    use tauri::{AppHandle, Manager, State};

    #[tauri::command]
    pub fn auth_save_tokens(
        state: State<'_, AppState>,
        payload: AuthTokensPayload,
    ) -> Result<(), CommandError> {
        state.auth_store.save_tokens(payload).map_err(Into::into)
    }

    #[tauri::command]
    pub fn auth_load_tokens(
        state: State<'_, AppState>,
        user_id: Option<String>,
    ) -> Result<Option<AuthTokensPayload>, CommandError> {
        state
            .auth_store
            .load_tokens(user_id.as_deref())
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn auth_clear_tokens(
        state: State<'_, AppState>,
        user_id: Option<String>,
    ) -> Result<(), CommandError> {
        state
            .auth_store
            .clear_tokens(user_id.as_deref())
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn local_settings_get(
        state: State<'_, AppState>,
        key: String,
        user_id: Option<String>,
    ) -> Result<Option<LocalSettingEntry>, CommandError> {
        state
            .db
            .get_setting(&key, user_id.as_deref())
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn local_settings_set(
        state: State<'_, AppState>,
        key: String,
        value: String,
        user_id: Option<String>,
    ) -> Result<LocalSettingEntry, CommandError> {
        state
            .db
            .set_setting(&key, &value, user_id.as_deref())
            .map_err(Into::into)
    }

    #[tauri::command]
    pub async fn cache_store_from_url(
        state: State<'_, AppState>,
        request: CacheStoreRequest,
    ) -> Result<CachedAssetResult, CommandError> {
        state
            .cache_manager
            .store_from_url(request)
            .await
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn cache_resolve_asset(
        state: State<'_, AppState>,
        user_id: String,
        asset_id: String,
    ) -> Result<CacheResolveResult, CommandError> {
        state
            .cache_manager
            .resolve_asset(&user_id, &asset_id)
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn cache_get_stats(
        state: State<'_, AppState>,
        user_id: String,
    ) -> Result<CacheStats, CommandError> {
        state
            .cache_manager
            .get_stats(&user_id, None)
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn cache_change_dir(
        app: AppHandle,
        state: State<'_, AppState>,
        new_dir: String,
    ) -> Result<CacheChangeDirResult, CommandError> {
        let res = state.cache_manager.change_dir(&new_dir)?;
        let _ = app
            .asset_protocol_scope()
            .allow_directory(&res.new_dir, true);
        Ok(res)
    }

    #[tauri::command]
    pub fn cache_cleanup(
        state: State<'_, AppState>,
        user_id: String,
        mode: CacheCleanupMode,
    ) -> Result<CacheCleanupResult, CommandError> {
        state
            .cache_manager
            .cleanup(&user_id, mode, None)
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn project_mirror_upsert(
        state: State<'_, AppState>,
        record: ProjectMirrorRecord,
    ) -> Result<(), CommandError> {
        state.db.upsert_project_mirror(&record).map_err(Into::into)
    }

    #[tauri::command]
    pub fn project_mirror_list(
        state: State<'_, AppState>,
        user_id: String,
    ) -> Result<Vec<ProjectMirrorRecord>, CommandError> {
        state.db.list_project_mirrors(&user_id).map_err(Into::into)
    }

    #[tauri::command]
    pub fn project_mirror_delete(
        state: State<'_, AppState>,
        user_id: String,
        project_id: String,
    ) -> Result<bool, CommandError> {
        state
            .db
            .delete_project_mirror(&user_id, &project_id)
            .map_err(Into::into)
    }

    #[tauri::command]
    pub async fn export_project_images(
        state: State<'_, AppState>,
        request: ExportProjectRequest,
    ) -> Result<ExportResult, CommandError> {
        state
            .exporter
            .export_project_images(request)
            .await
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn announcement_mark_read(
        state: State<'_, AppState>,
        user_id: String,
        announcement_id: String,
    ) -> Result<(), CommandError> {
        state
            .db
            .mark_announcement_read(&user_id, &announcement_id, Utc::now().timestamp())
            .map_err(Into::into)
    }

    #[tauri::command]
    pub fn announcement_list_read(
        state: State<'_, AppState>,
        user_id: String,
    ) -> Result<Vec<ReadAnnouncementRecord>, CommandError> {
        state
            .db
            .list_read_announcements(&user_id)
            .map_err(Into::into)
    }

    #[tauri::command]
    pub async fn updater_check_and_install(
        app: AppHandle,
        auto_install: Option<bool>,
    ) -> Result<UpdateCheckResult, CommandError> {
        check_and_install_update(&app, auto_install.unwrap_or(false))
            .await
            .map_err(Into::into)
    }
}

#[cfg(feature = "tauri-app")]
pub use tauri_commands::*;
