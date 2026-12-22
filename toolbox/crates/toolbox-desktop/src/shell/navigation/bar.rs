use super::*;
impl Desk {
    pub(super) fn bar(&self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let title = match self.screen {
            Screen::Studio => self.book.name(&self.book.selected),
            Screen::Library => "作品库".into(),
            Screen::Wallet => "额度中心".into(),
            Screen::Settings => "设置".into(),
            Screen::Password => if self.needs_password() { "设置密码" } else { "修改密码" }.into(),
            Screen::Support => "售后支持".into(),
            Screen::Inbox => "消息".into(),
            Screen::Auth => String::new(),
        };
        let height = if f32::from(w.viewport_size().height) < 810. { 66. } else { 74. };
        let mut bar = row()
            .w_full()
            .h(px(height))
            .px(px(4.))
            .gap(px(12.))
            .flex_shrink_0()
            .child(c.title(title).max_w(px(310.)).truncate());
        if self.screen != Screen::Studio {
            return bar.child(space()).child(self.button(
                "back",
                "返回工作区",
                Tone::Selected,
                cx,
                |s, w, cx| s.route(Screen::Studio, w, cx),
            ));
        }
        if self.focus_mode {
            return bar.child(space()).child(self.button(
                "return",
                "退出大图  Esc",
                Tone::Selected,
                cx,
                |s, _, cx| {
                    s.focus_mode = false;
                    cx.notify()
                },
            ));
        }
        if let Some(p) = self.book.project() {
            bar = self.project_bar(bar, p, w, cx);
        } else {
            bar = bar
                .child(icon(Icon::FilePenLine, 15., c.sub))
                .child(c.hint(self.status(&self.book.selected)))
                .child(space());
        }
        bar.child(self.glyph("sync", "同步作品与额度", Icon::RefreshCw, cx, |s, _, cx| {
            s.images.retry();
            s.synchronize();
            s.notice.clear();
            cx.notify()
        }))
    }

    fn project_bar(&self, mut bar: Div, p: &Project, w: &Window, cx: &Context<Self>) -> Div {
        let c = self.c;
        let now = chrono::Utc::now();
        let online = !self.local_only();
        let expiry = if !online {
            "本机副本".into()
        } else if !p.writable(now) {
            "云端已到期".into()
        } else {
            let hrs = (p.expires_at - now).num_hours().max(1);
            if hrs <= 48 {
                format!("云端剩 {hrs} 小时")
            } else {
                format!("云端剩 {} 天", (hrs + 23) / 24)
            }
        };
        let hits = self.book.hits(p);
        let count = p.sections.iter().filter(|s| s.active().is_some()).count();
        let warn = if (p.expires_at - now).num_hours() <= 48 { c.warn } else { c.sub };
        bar = bar.child(
            row()
                .gap(px(5.))
                .child(icon(if online { Icon::Cloud } else { Icon::HardDrive }, 15., warn))
                .child(text(expiry, 12., warn)),
        );
        if count > 0 && f32::from(w.viewport_size().width) > 980. {
            bar = bar.child(row().gap(px(5.)).child(icon(Icon::CircleCheck, 15., c.good)).child(text(
                format!("本机已缓存 {hits}/{count}"),
                12.,
                c.good,
            )));
        }
        bar = bar.child(space());
        if online && p.writable(now) && count > 0 {
            let busy = self.busy.contains(&format!("clone-{}", p.id));
            bar = bar.child(self.button(
                "clone",
                if busy { "正在复制…" } else { "再做一套" },
                if busy { Tone::Off } else { Tone::Quiet },
                cx,
                |s, _, cx| s.clone_product(cx),
            ));
        }
        let n = if online && p.writable(now) { count } else { hits };
        if n > 0 {
            bar = bar.child(
                self.button("export", format!("↓  导出 {n} 张"), Tone::Primary, cx, |s, w, cx| {
                    s.export_dialog(w, cx)
                })
                .h(px(40.))
                .px(px(20.)),
            );
        }

        bar
    }

    pub(super) fn offline_bar(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let required = self.api.as_ref().is_some_and(|a| a.blocked());
        let label = if required {
            "检查更新"
        } else if self.busy.contains("restore") {
            "正在连接…"
        } else {
            "重新连接"
        };
        let status = if required { "需更新后才能同步" } else { "暂时无法连接" };
        row()
            .w_full()
            .flex_shrink_0()
            .gap(px(9.))
            .bg(c.panel)
            .rounded(px(12.))
            .mb(px(8.))
            .px(px(14.))
            .py(px(4.))
            .child(icon(Icon::Cloud, 16., c.warn))
            .child(text(format!("{status}，可以编辑本机草稿、查看和导出已缓存的成图。"), 13., c.text))
            .child(space())
            .child(self.button("reconnect", label, Tone::Selected, cx, |s, _, cx| {
                s.synchronize();
                cx.notify()
            }))
    }
}
