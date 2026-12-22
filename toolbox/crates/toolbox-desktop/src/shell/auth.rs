mod session;
use super::*;

impl Desk {
    pub(super) fn begin_sso(&mut self, screen: api::FirstScreen, cx: &mut Context<Self>) {
        let Some(api) = self.api.clone() else { return };
        self.sso_gen += 1;
        let generation = self.sso_gen;
        let tx = self.tx.clone();
        let epoch = self.epoch;
        self.notice.clear();
        self.start(format!("sso:{generation}"), async move {
            let flow = api.prepare_sso(screen).await?;
            let _ = tx
                .send(Event {
                    epoch,
                    tag: String::new(),
                    result: Ok(Msg::SsoOpened(generation, flow.auth_url.clone())),
                })
                .await;
            let profile = api.complete_sso(flow).await?;
            Ok(Msg::Session(api::Resume::Online(profile)))
        });
        cx.notify();
    }

    pub(super) fn cancel_sso(&mut self, cx: &mut Context<Self>) {
        self.sso_gen += 1;
        if let Some(api) = &self.api {
            api.cancel_sso();
        }
        self.sso_url = None;
        self.busy.retain(|k| !k.starts_with("sso:"));
        self.notice.clear();
        cx.notify();
    }

    pub(super) fn auth_view(&mut self, _w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let busy = self.busy.contains("restore")
            || self.busy.contains("load")
            || self.busy.iter().any(|k| k.starts_with("sso:"));
        let card = if let Some(url) = self.sso_url.clone() {
            self.sso_waiting_card(url, cx)
        } else {
            self.sso_entry_card(busy, cx)
        };
        col()
            .size_full()
            .items_center()
            .justify_center()
            .gap(px(22.))
            .child(self.brand())
            .child(c.panel().w(px(410.)).p(px(36.)).child(card))
            .child(c.hint(format!("Ozon 工具箱    ·    v{}", api::VERSION)))
    }

    fn sso_entry_card(&self, busy: bool, cx: &Context<Self>) -> Div {
        let c = self.c;
        let off = busy || self.api.is_none();
        let mut form = col()
            .gap(px(12.))
            .child(c.title("登录熊掌柜"))
            .child(c.hint("使用手机号验证码或密码登录；新用户请通过手机号验证码快速注册"))
            .child(div().h(px(6.)));
        if !self.notice.is_empty() {
            form = form.child(text(self.notice.clone(), 13., if self.problem { c.error } else { c.good }));
        }
        form.child(
            self.button(
                "sso-login",
                if busy { "正在准备登录…" } else { "登录熊掌柜账号" },
                if off { Tone::Off } else { Tone::Primary },
                cx,
                |s, _, cx| s.begin_sso(api::FirstScreen::SignIn, cx),
            )
            .w_full()
            .h(px(43.)),
        )
        .child(
            self.button(
                "sso-register",
                "手机号快速注册",
                if off { Tone::Off } else { Tone::Selected },
                cx,
                |s, _, cx| s.begin_sso(api::FirstScreen::Register, cx),
            )
            .w_full()
            .h(px(43.)),
        )
        .child(c.hint("将打开系统浏览器完成安全认证，短信验证码与密码均由认证中心托管。"))
    }

    fn sso_waiting_card(&self, url: String, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut form = col()
            .gap(px(12.))
            .child(c.title("请在浏览器中完成登录"))
            .child(c.hint("完成认证后会自动返回熊掌柜。若浏览器未自动打开，请点击下方按钮重试。"))
            .child(div().h(px(4.)));
        if !self.notice.is_empty() {
            form = form.child(text(self.notice.clone(), 13., if self.problem { c.error } else { c.good }));
        }
        form.child(
            self.button("reopen-browser", "重新打开浏览器", Tone::Primary, cx, move |_, _, _| {
                let _ = open::that_detached(&url);
            })
            .w_full()
            .h(px(43.)),
        )
        .child(self.button("cancel-sso", "取消登录", Tone::Quiet, cx, |s, _, cx| s.cancel_sso(cx)))
    }
}
