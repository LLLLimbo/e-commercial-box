#![cfg_attr(all(windows, not(debug_assertions)), windows_subsystem = "windows")]

mod book;
mod shell;
#[cfg(test)]
mod tests;

use gpui_kit::*;
use std::sync::Arc;
use toolbox_core::local::Storage;

fn main() {
    let rt = Arc::new(
        tokio::runtime::Builder::new_multi_thread()
            .enable_all()
            .worker_threads(4)
            .max_blocking_threads(6)
            .build()
            .expect("Tokio runtime"),
    );
    let app = gpui_kit::application().with_assets(gpui_kit::assets::AllAssets);
    app.run(move |cx| {
        gpui_kit::init(cx);
        shell::commands::init(cx);
        cx.on_window_closed(|cx, _| {
            if cx.windows().is_empty() {
                cx.quit()
            }
        })
        .detach();
        let bounds = Bounds::centered(None, size(px(1400.), px(880.)), cx);
        let options = WindowOptions {
            window_bounds: Some(WindowBounds::Windowed(bounds)),
            window_min_size: Some(size(px(1200.), px(760.)).min(&bounds.size)),
            titlebar: Some(TitlebarOptions {
                title: Some("熊掌柜 Ozon 工具箱".into()),
                appears_transparent: false,
                traffic_light_position: None,
            }),
            ..Default::default()
        };
        let storage = Storage::desktop();
        gpui_kit::open_window(options, cx, move |window, cx| {
            cx.activate(true);
            cx.new(|cx| shell::Desk::new(storage, rt, window, cx))
        })
        .detach_and_log_err(cx);
    });
}
