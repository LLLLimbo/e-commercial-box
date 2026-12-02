pub mod auth_store;
pub mod cache_manager;
pub mod commands;
pub mod db;
pub mod error;
pub mod exporter;
pub mod models;
pub mod updater;

#[cfg(feature = "tauri-app")]
mod app_runner {
    use crate::auth_store::AuthStore;
    use crate::cache_manager::{parse_ozon_asset_uri, CacheManager};
    use crate::commands::AppState;
    use crate::db::Database;
    use crate::exporter::Exporter;
    use std::sync::Arc;
    use tauri::Manager;

    fn handle_asset_protocol(
        ctx: tauri::UriSchemeContext<'_, tauri::Wry>,
        request: tauri::http::Request<Vec<u8>>,
    ) -> tauri::http::Response<Vec<u8>> {
        let uri_str = request.uri().to_string();
        let parsed = match parse_ozon_asset_uri(&uri_str) {
            Ok(p) => p,
            Err(_) => {
                return tauri::http::Response::builder()
                    .status(400)
                    .body(b"invalid asset uri".to_vec())
                    .unwrap_or_default();
            }
        };

        let state = ctx.app_handle().state::<AppState>();
        match state.cache_manager.resolve_protocol_file(&parsed) {
            Ok(Some((path, mime))) => match std::fs::read(&path) {
                Ok(bytes) => tauri::http::Response::builder()
                    .status(200)
                    .header("Content-Type", mime)
                    .header("Cache-Control", "private, max-age=31536000, immutable")
                    .body(bytes)
                    .unwrap_or_default(),
                Err(_) => tauri::http::Response::builder()
                    .status(500)
                    .body(b"failed to read cached file".to_vec())
                    .unwrap_or_default(),
            },
            Ok(None) => tauri::http::Response::builder()
                .status(404)
                .body(b"asset not found".to_vec())
                .unwrap_or_default(),
            Err(_) => tauri::http::Response::builder()
                .status(403)
                .body(b"forbidden".to_vec())
                .unwrap_or_default(),
        }
    }

    pub fn run() {
        tauri::Builder::default()
            .plugin(tauri_plugin_updater::Builder::new().build())
            .register_uri_scheme_protocol("ozonasset", handle_asset_protocol)
            .setup(|app| {
                let data_dir = app.path().app_data_dir()?;
                let default_cache_dir = app.path().app_cache_dir()?.join("ozon-assets");
                let db_path = data_dir.join("toolbox.db");

                let db = Arc::new(Database::open(&db_path)?);
                let auth_store = Arc::new(AuthStore::new(
                    db.clone(),
                    data_dir.to_string_lossy().as_ref(),
                ));
                let cache_manager = Arc::new(CacheManager::new(db.clone(), default_cache_dir)?);
                let exporter = Arc::new(Exporter::new(cache_manager.clone()));

                let active_cache_dir = cache_manager.current_cache_dir()?;
                let _ = app
                    .asset_protocol_scope()
                    .allow_directory(&active_cache_dir, true);

                app.manage(AppState {
                    db,
                    auth_store,
                    cache_manager,
                    exporter,
                });

                #[cfg(target_os = "windows")]
                if let Some(window) = app.get_webview_window("main") {
                    let _ = window.set_decorations(false);
                }

                Ok(())
            })
            .invoke_handler(tauri::generate_handler![
                crate::commands::auth_save_tokens,
                crate::commands::auth_load_tokens,
                crate::commands::auth_clear_tokens,
                crate::commands::local_settings_get,
                crate::commands::local_settings_set,
                crate::commands::cache_store_from_url,
                crate::commands::cache_resolve_asset,
                crate::commands::cache_get_stats,
                crate::commands::cache_change_dir,
                crate::commands::cache_cleanup,
                crate::commands::project_mirror_upsert,
                crate::commands::project_mirror_list,
                crate::commands::project_mirror_delete,
                crate::commands::export_project_images,
                crate::commands::announcement_mark_read,
                crate::commands::announcement_list_read,
                crate::commands::updater_check_and_install,
            ])
            .run(tauri::generate_context!())
            .expect("error while running Bear Ozon Toolbox");
    }
}

#[cfg(feature = "tauri-app")]
pub use app_runner::run;
