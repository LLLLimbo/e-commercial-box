use super::*;
use tokio::task::spawn_blocking;

pub(in crate::shell) fn bytes(n: u64) -> String {
    if n >= 1_073_741_824 {
        format!("{:.2} GB", n as f64 / 1_073_741_824.)
    } else if n >= 1_048_576 {
        format!("{:.1} MB", n as f64 / 1_048_576.)
    } else {
        format!("{} KB", n.div_ceil(1024))
    }
}

impl Desk {
    pub(in crate::shell) fn open_settings(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        self.route(Screen::Settings, w, cx);
        self.cache_op(None, None);
    }

    pub(in crate::shell) fn cache_op(&mut self, dir: Option<PathBuf>, mode: Option<CacheCleanupMode>) {
        let cache = self.storage.as_ref().unwrap().cache.clone();
        let user = self.account.as_ref().unwrap().user.clone();
        self.start("cache", async move {
            spawn_blocking(move || {
                let mut message = None;
                if let Some(dir) = dir {
                    let res = cache.change_dir(&dir.to_string_lossy())?;
                    message = Some(format!("缓存已迁移，共 {} 个文件。", res.migrated_files));
                }
                if let Some(mode) = mode {
                    let res = cache.cleanup(&user, mode, None)?;
                    message = Some(format!(
                        "已清理 {} 张图片，释放 {}。",
                        res.deleted_count,
                        bytes(res.freed_bytes)
                    ));
                }
                let stats = cache.get_stats(&user, None)?;
                let ids = cache.valid_assets(&user)?.into_iter().map(|a| a.asset_id).collect();
                Ok(Msg::Panel(Change::Cache(stats, ids, message)))
            })
            .await?
        });
    }

    fn setting(&mut self, key: &'static str, value: String) {
        let db = self.storage.as_ref().unwrap().db.clone();
        self.start("", async move {
            spawn_blocking(move || db.set_setting(key, &value, None)).await??;
            Ok(Msg::Saved)
        });
    }

    pub(super) fn settings(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut modes = row().gap(px(7.));
        for (mode, label) in [("light", "浅色"), ("dark", "深色"), ("system", "跟随系统")] {
            let tone = if self.theme == mode { Tone::Selected } else { Tone::Secondary };
            modes = modes.child(self.button(mode, label, tone, cx, move |s, w, cx| {
                s.theme = mode.into();
                s.c = Colors::theme(mode, w, cx);
                s.setting("theme", mode.to_owned());
                cx.notify()
            }));
        }
        modes = modes.child(space()).child(self.button(
            "motion",
            if self.reduced { "✓  已减弱动效" } else { "减弱动效" },
            Tone::Secondary,
            cx,
            |s, _, cx| {
                s.reduced = !s.reduced;
                motion::apply(s.reduced, cx);
                s.setting("reduce_motion", s.reduced.to_string());
                cx.notify()
            },
        ));
        let mut panel =
            col().gap(px(16.)).child(c.title("外观")).child(modes).child(c.line()).child(c.title("图片缓存"));
        panel = self.cache_settings(panel, cx);
        panel
            .child(c.line())
            .child(
                row()
                    .gap(px(12.))
                    .child(c.title("版本更新"))
                    .child(c.hint(format!("当前版本  {}", api::VERSION)))
                    .child(space())
                    .child(self.button("update", "检查更新", Tone::Selected, cx, |s, _, cx| {
                        s.check_update(true);
                        cx.notify()
                    })),
            )
            .child(c.hint(self.panels.update_note.clone()))
    }

    fn cache_settings(&self, mut panel: Div, cx: &Context<Self>) -> Div {
        let c = self.c;
        if let Some(stats) = &self.panels.cache {
            let status = format!(
                "本机 {} 张  ·  {}    可重新下载 {} 张    仅本机保留 {} 张",
                stats.total_count,
                bytes(stats.total_bytes),
                stats.redownloadable_count,
                stats.expired_only_count
            );
            panel = panel
                .child(c.hint(status))
                .child(text(stats.cache_dir.clone(), 13., c.text))
                .child(c.hint("更换目录会迁移这台设备上的图片缓存。清理只影响当前账号。"));
            let busy = self.busy.contains("cache");
            panel = panel.child(
                row()
                    .gap(px(8.))
                    .flex_wrap()
                    .child(self.button(
                        "choose-cache",
                        "更换目录",
                        if busy { Tone::Off } else { Tone::Secondary },
                        cx,
                        |s, w, cx| s.choose_directory(false, w, cx),
                    ))
                    .child(self.button(
                        "clear-cache",
                        "清理可下载图片",
                        if busy || stats.redownloadable_count == 0 { Tone::Off } else { Tone::Selected },
                        cx,
                        |s, _, cx| {
                            s.modal = Some(Dialog::Clean(CacheCleanupMode::Redownloadable7d));
                            cx.notify()
                        },
                    ))
                    .child(self.button(
                        "clear-all",
                        "清理全部",
                        if busy || stats.total_count == 0 { Tone::Off } else { Tone::Secondary },
                        cx,
                        |s, _, cx| {
                            s.modal = Some(Dialog::Clean(CacheCleanupMode::All));
                            cx.notify()
                        },
                    )),
            );
            if busy {
                panel = panel.child(c.hint("正在处理本机缓存…"))
            }
        }
        panel
    }
}
