use super::*;

impl Desk {
    pub(in crate::shell) fn open_wallet(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        self.route(Screen::Wallet, w, cx);
        if self.local_only() {
            return;
        }
        self.refresh_quota();
        self.load_ledger(1);
    }
    pub(in crate::shell) fn load_ledger(&mut self, page: usize) {
        let api = self.api.clone().unwrap();
        self.start("ledger", async move { Ok(Msg::Panel(Change::Ledger(api.ledger(page).await?))) });
    }
    pub(super) fn wallet(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let mut totals = row().gap(px(10.));
        for (label, n) in [
            ("可用额度", self.quota.map(|q| q.available_quota)),
            ("已冻结", self.quota.map(|q| q.frozen_quota)),
            ("累计生成", self.quota.map(|q| q.total_generated)),
        ] {
            let value = n.map_or("同步中".into(), |v| v.to_string());
            totals = totals.child(
                col()
                    .flex_1()
                    .bg(c.soft)
                    .rounded(px(12.))
                    .p(px(18.))
                    .gap(px(7.))
                    .child(c.hint(label))
                    .child(text(value, 24., c.text).font_weight(FontWeight::SEMIBOLD)),
            );
        }

        let panel = col()
            .gap(px(16.))
            .child(c.title("额度中心"))
            .child(totals)
            .child(self.redeem_field(w, cx))
            .child(c.line())
            .child(row().child(c.title("额度流水")).child(space()).child(self.glyph(
                "refresh-ledger",
                "刷新流水",
                Icon::RefreshCw,
                cx,
                |s, _, cx| {
                    s.refresh_quota();
                    s.load_ledger(1);
                    cx.notify()
                },
            )));
        self.ledger_rows(panel, cx)
    }

    fn redeem_field(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let busy = self.busy.contains("redeem");
        row()
            .gap(px(12.))
            .child(div().flex_1().min_w_0().child(self.field(Field::Code, "粘贴兑换码", "", 42., w, cx)))
            .child(self.button(
                "apply-code",
                "兑换额度",
                if busy { Tone::Off } else { Tone::Primary },
                cx,
                |s, _, cx| {
                    let code = s.value(Field::Code, cx);
                    if code.trim().is_empty() {
                        s.feedback("请输入兑换码。", true);
                        cx.notify();
                        return;
                    }
                    let api = s.api.clone().unwrap();
                    s.start("redeem", async move {
                        let credit = api.redeem(&code, &uuid::Uuid::new_v4().to_string()).await?;
                        Ok(Msg::Panel(Change::Redeemed(credit.added_quota)))
                    });
                    cx.notify();
                },
            ))
    }

    fn ledger_rows(&self, mut panel: Div, cx: &Context<Self>) -> Div {
        let c = self.c;
        let Some(ledger) = &self.panels.ledger else { return panel.child(c.hint("正在同步流水…")) };
        if ledger.items.is_empty() {
            return panel.child(c.hint("暂无额度变动"));
        }
        panel = panel.child(
            row()
                .px(px(12.))
                .child(c.hint("时间").w(px(166.)))
                .child(c.hint("类型").flex_1())
                .child(c.hint("可用变动").w(px(96.)))
                .child(c.hint("冻结变动").w(px(96.)))
                .child(c.hint("可用余额").w(px(80.))),
        );
        for entry in &ledger.items {
            let time = entry.created_at.with_timezone(&chrono::Local).format("%Y-%m-%d %H:%M").to_string();
            panel = panel.child(
                row()
                    .px(px(12.))
                    .child(c.hint(time).w(px(166.)))
                    .child(text(entry.label(), 13., c.text).flex_1())
                    .child(text(format!("{:+}", entry.delta_available), 13., c.text).w(px(96.)))
                    .child(text(format!("{:+}", entry.delta_frozen), 13., c.sub).w(px(96.)))
                    .child(text(entry.balance_after.to_string(), 13., c.text).w(px(80.))),
            );
        }
        let page = ledger.page.max(1);
        panel.child(
            row()
                .gap(px(10.))
                .justify_end()
                .child(self.button(
                    "older",
                    "上一页",
                    if page > 1 { Tone::Secondary } else { Tone::Off },
                    cx,
                    move |s, _, cx| {
                        s.load_ledger(page - 1);
                        cx.notify()
                    },
                ))
                .child(c.hint(format!("第 {page} 页")))
                .child(self.button(
                    "newer",
                    "下一页",
                    if page * 20 < ledger.total { Tone::Secondary } else { Tone::Off },
                    cx,
                    move |s, _, cx| {
                        s.load_ledger(page + 1);
                        cx.notify()
                    },
                )),
        )
    }
}
