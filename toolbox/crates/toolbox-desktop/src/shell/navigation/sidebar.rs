use super::*;
impl Desk {
    pub(super) fn sidebar(&mut self, slim: bool, tight: bool, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let mut logo = row().w_full().h(px(74.)).flex_shrink_0().px(px(3.));
        if !slim {
            logo = logo.child(self.brand()).child(space());
        }
        logo = logo.child(self.glyph(
            "compact",
            "切换商品栏",
            if slim { Icon::PanelLeftOpen } else { Icon::PanelLeft },
            cx,
            |s, _, cx| {
                s.compact = !s.compact;
                cx.notify();
            },
        ));
        let mut nav = col().px(px(if slim { 7. } else { 12. })).gap(px(5.)).child(logo).child(
            self.button(
                "new",
                if slim { "＋" } else { "＋  新建商品" },
                Tone::Selected,
                cx,
                |s, w, cx| s.new_draft(w, cx),
            )
            .w_full()
            .h(px(42.))
            .mb(px(6.)),
        );
        let todo = self.book.rows(Filter::Todo, "").len();
        for (label, i, filter) in
            [("作品库", Icon::LayoutGrid, Filter::All), ("待处理", Icon::ListChecks, Filter::Todo)]
        {
            let active = self.screen == Screen::Library && self.filter == filter;
            let button = self.nav(label, i, active, slim, cx, move |s, w, cx| s.open_library(filter, w, cx));
            nav = nav.child(if filter == Filter::Todo && todo > 0 && !slim {
                button.child(space()).child(c.badge(todo.to_string(), c.primary))
            } else {
                button
            });
        }
        if !slim {
            nav = nav.child(c.hint("最近商品").mt(px(16.)).pl(px(10.)).mb(px(6.)));
        }
        nav = nav.child(self.recent_items(slim, cx));
        self.account_navigation(nav, slim, tight, cx)
    }
    fn recent_items(&mut self, slim: bool, cx: &Context<Self>) -> Stateful<Div> {
        let c = self.c;
        let mut recent = col().flex_1().gap(px(4.)).id("recent").overflow_y_scroll();
        let ids = self.book.rows(Filter::All, "");
        for id in ids.into_iter().take(16) {
            let active = id == self.book.selected && self.screen == Screen::Studio;
            let name = self.book.name(&id);
            let thumb = self.thumb(self.cover(&id), if slim { 28. } else { 32. }, 42.);
            let status = self.status(&id);
            let color = if self.book.runs.waiting(&id).is_some() { c.warn } else { c.sub };
            let mut line = self
                .tap(format!("recent-{id}"), name.clone(), cx, move |s, w, cx| s.select(&id, w, cx))
                .w_full()
                .flex_shrink_0()
                .h(px(60.))
                .px(px(if slim { 7. } else { 8. }))
                .gap(px(9.))
                .when(active, |s| s.bg(c.selected))
                .hover(|s| s.bg(c.selected))
                .child(thumb);
            if !slim {
                line = line.child(
                    col()
                        .flex_1()
                        .gap(px(3.))
                        .child(text(name, 13., c.text).truncate())
                        .child(text(status, 11.5, color).truncate()),
                );
            }
            recent = recent.child(line);
        }

        recent
    }
    fn account_navigation(&self, nav: Div, slim: bool, tight: bool, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut wallet =
            self.nav("可用额度", Icon::Gem, self.screen == Screen::Wallet, slim, cx, |s, w, cx| {
                s.open_wallet(w, cx)
            });
        if !slim {
            let value = if self.local_only() {
                "离线".into()
            } else {
                self.quota.map(|q| q.available_quota.to_string()).unwrap_or_else(|| "同步中".into())
            };
            wallet =
                wallet.child(space()).child(text(value, 13., c.primary).font_weight(FontWeight::SEMIBOLD));
        }
        let phone = self.profile.as_ref().map(Profile::masked_phone).unwrap_or_else(|| "本机工作区".into());
        let mut bottom = row().gap(px(4.)).h(px(46.)).flex_shrink_0();
        if !slim {
            bottom = bottom
                .child(
                    self.tap("account", "账户和设置", cx, |s, w, cx| s.open_settings(w, cx))
                        .flex_1()
                        .gap(px(6.))
                        .when(!tight, |item| {
                            item.child(
                                row()
                                    .size(px(30.))
                                    .rounded_full()
                                    .bg(c.selected)
                                    .justify_center()
                                    .child(text("熊", 14., c.primary)),
                            )
                        })
                        .child(c.hint(phone).truncate()),
                )
                .child(self.glyph("notifications", "消息", Icon::Bell, cx, |s, w, cx| {
                    s.route(Screen::Inbox, w, cx)
                }));
        }
        nav.child(wallet).child(c.line().my(px(5.))).child(bottom.child(self.glyph(
            "settings",
            "设置",
            Icon::Settings,
            cx,
            |s, w, cx| s.open_settings(w, cx),
        )))
    }

    fn nav(
        &self,
        label: &'static str,
        i: Icon,
        active: bool,
        slim: bool,
        cx: &Context<Self>,
        cb: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) -> Stateful<Div> {
        let c = self.c;
        let tone = if active { c.primary } else { c.text };
        self.tap(label, label, cx, cb)
            .gap(px(10.))
            .px(px(10.))
            .h(px(39.))
            .flex_shrink_0()
            .when(active, |s| s.bg(c.selected))
            .hover(|s| s.bg(c.selected))
            .child(icon(i, 16., tone))
            .when(!slim, |s| s.child(text(label, 13., tone)))
    }
}
