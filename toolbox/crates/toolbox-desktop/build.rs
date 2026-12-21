use std::env;

fn main() -> std::io::Result<()> {
    if env::var("CARGO_CFG_TARGET_OS").as_deref() != Ok("windows") {
        return Ok(());
    }
    let icon = "../../src-tauri/icons/icon.ico";
    println!("cargo:rerun-if-changed={icon}");
    let mut resources = winresource::WindowsResource::new();
    resources
        .set("ProductName", "熊掌柜Ozon工具箱")
        .set("FileDescription", "熊掌柜 Ozon 工具箱")
        .set("OriginalFilename", "toolbox-desktop.exe")
        .set_icon(icon);
    if env::var("TARGET").as_deref() == Ok("x86_64-pc-windows-gnu") && !cfg!(windows) {
        resources.set_windres_path("x86_64-w64-mingw32-windres").set_ar_path("x86_64-w64-mingw32-ar");
    }
    resources.compile()
}
