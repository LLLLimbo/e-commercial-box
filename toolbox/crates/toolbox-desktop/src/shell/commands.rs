use super::*;
use gpui_kit::component::input;

actions!(
    toolbox,
    [
        NewProduct,
        OpenLibrary,
        ExportImages,
        Preferences,
        FullScreen,
        Minimize,
        CloseWindow,
        HideApp,
        HideOthers,
        ShowAll,
        QuitApp
    ]
);

pub(crate) fn init(cx: &mut App) {
    let mac = cfg!(target_os = "macos");
    let scope = Some("Toolbox");
    cx.bind_keys([
        KeyBinding::new(if mac { "cmd-n" } else { "ctrl-n" }, NewProduct, scope),
        KeyBinding::new(if mac { "cmd-l" } else { "ctrl-l" }, OpenLibrary, scope),
        KeyBinding::new(if mac { "cmd-e" } else { "ctrl-e" }, ExportImages, scope),
        KeyBinding::new(if mac { "cmd-," } else { "ctrl-," }, Preferences, scope),
        KeyBinding::new(if mac { "cmd-v" } else { "ctrl-v" }, input::Paste, scope),
        KeyBinding::new(if mac { "ctrl-cmd-f" } else { "f11" }, FullScreen, None),
    ]);
    if mac {
        cx.bind_keys([
            KeyBinding::new("cmd-m", Minimize, None),
            KeyBinding::new("cmd-w", CloseWindow, None),
            KeyBinding::new("cmd-h", HideApp, None),
            KeyBinding::new("cmd-alt-h", HideOthers, None),
            KeyBinding::new("cmd-q", QuitApp, None),
        ]);
        cx.on_action(|_: &QuitApp, cx| cx.quit());
        cx.on_action(|_: &HideApp, cx| cx.hide());
        cx.on_action(|_: &HideOthers, cx| cx.hide_other_apps());
        cx.on_action(|_: &ShowAll, cx| cx.unhide_other_apps());
        cx.set_menus(mac_menus());
    }
}

fn mac_menus() -> [Menu; 4] {
    [
        Menu::new("熊掌柜 Ozon 工具箱").items([
            MenuItem::action("设置…", Preferences),
            MenuItem::separator(),
            MenuItem::os_submenu("服务", SystemMenuType::Services),
            MenuItem::separator(),
            MenuItem::action("隐藏熊掌柜 Ozon 工具箱", HideApp),
            MenuItem::action("隐藏其他", HideOthers),
            MenuItem::action("全部显示", ShowAll),
            MenuItem::separator(),
            MenuItem::action("退出熊掌柜 Ozon 工具箱", QuitApp),
        ]),
        Menu::new("文件").items([
            MenuItem::action("新建商品", NewProduct),
            MenuItem::action("打开作品库", OpenLibrary),
            MenuItem::action("导出图片…", ExportImages),
            MenuItem::separator(),
            MenuItem::action("关闭窗口", CloseWindow),
        ]),
        Menu::new("编辑").items([
            MenuItem::os_action("撤销", input::Undo, OsAction::Undo),
            MenuItem::os_action("重做", input::Redo, OsAction::Redo),
            MenuItem::separator(),
            MenuItem::os_action("剪切", input::Cut, OsAction::Cut),
            MenuItem::os_action("复制", input::Copy, OsAction::Copy),
            MenuItem::os_action("粘贴", input::Paste, OsAction::Paste),
            MenuItem::os_action("全选", input::SelectAll, OsAction::SelectAll),
        ]),
        Menu::new("窗口")
            .items([MenuItem::action("最小化", Minimize), MenuItem::action("切换全屏", FullScreen)]),
    ]
}

impl Desk {
    pub(super) fn with_commands(&self, view: Div, w: &Window, cx: &Context<Self>) -> Div {
        let view = view
            .key_context("Toolbox")
            .on_action(|_: &FullScreen, w, _| w.toggle_fullscreen())
            .on_action(|_: &Minimize, w, _| w.minimize_window())
            .on_action(|_: &CloseWindow, w, _| w.remove_window());
        if self.screen == Screen::Auth || self.modal.is_some() {
            return view;
        }
        let view = view
            .on_action(cx.listener(|s, _: &NewProduct, w, cx| s.new_draft(w, cx)))
            .on_action(cx.listener(|s, _: &OpenLibrary, w, cx| s.open_library(Filter::All, w, cx)))
            .on_action(cx.listener(|s, _: &Preferences, w, cx| s.open_settings(w, cx)));
        if self.screen != Screen::Studio || self.typing(w, cx) {
            return view;
        }
        if self.book.draft().is_some() {
            view.on_action(cx.listener(|s, _: &input::Paste, _, cx| s.paste(cx)))
        } else {
            view.on_action(cx.listener(|s, _: &ExportImages, w, cx| s.export_dialog(w, cx)))
        }
    }
}
