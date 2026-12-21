mod session;
use super::*;

impl Desk {
    fn phone(&self, cx: &App) -> Option<String> {
        let phone = self.value(Field::Phone, cx).trim().to_string();
        (phone.len() == 11 && phone.starts_with('1') && phone.bytes().all(|b| b.is_ascii_digit()))
            .then_some(phone)
    }
    pub(super) fn submit_auth(&mut self, cx: &mut Context<Self>) {
        let Some(api) = self.api.clone() else { return };
        let Some(phone) = self.phone(cx) else {
            self.feedback("请输入 11 位手机号", true);
            cx.notify();
            return;
        };
        let password = self.value(Field::Password, cx);
        let code = self.value(Field::Sms, cx);
        let mode = self.auth_mode;
        if password.is_empty() || (mode != AuthMode::Login && code.trim().is_empty()) {
            self.feedback("请填完登录信息", true);
            cx.notify();
            return;
        }
        self.notice.clear();
        self.start("auth", async move {
            if mode == AuthMode::Reset {
                api.reset_password(&phone, &code, &password).await?;
                Ok(Msg::Reset)
            } else {
                let sms = (mode == AuthMode::Register).then_some(code.as_str());
                Ok(Msg::Session(api::Resume::Online(api.login(&phone, &password, sms).await?)))
            }
        });
        cx.notify();
    }
    fn sms(&mut self, cx: &mut Context<Self>) {
        let Some(api) = self.api.clone() else { return };
        let Some(phone) = self.phone(cx) else {
            self.feedback("请输入 11 位手机号", true);
            cx.notify();
            return;
        };
        let register = self.auth_mode == AuthMode::Register;
        self.start("sms", async move { Ok(Msg::Sms(api.send_sms(&phone, register).await?)) });
        cx.notify();
    }
    fn switch_auth(&mut self, mode: AuthMode, cx: &mut Context<Self>) {
        self.auth_mode = mode;
        self.form.retain(|k, _| *k == Field::Phone);
        self.notice.clear();
        cx.notify();
    }

    pub(super) fn auth_view(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let busy = ["auth", "restore", "load"].iter().any(|id| self.busy.contains(*id));
        let login = self.auth_mode == AuthMode::Login;
        let (heading, cta) = match self.auth_mode {
            AuthMode::Login => ("登录熊掌柜", "登录"),
            AuthMode::Register => ("注册账号", "注册并登录"),
            AuthMode::Reset => ("重置密码", "保存新密码"),
        };
        let mut form = col()
            .gap(px(12.))
            .child(c.title(heading))
            .child(c.hint("使用手机号管理商品图片和生成任务"))
            .child(div().h(px(4.)))
            .child(self.field(Field::Phone, "手机号", "", 44., w, cx));
        if !login {
            form = form.child(self.sms_field(w, cx));
        }
        let label = if login { "密码" } else { "设置新密码" };
        form = form.child(self.field(Field::Password, label, "", 44., w, cx));
        if !self.notice.is_empty() {
            form = form.child(text(self.notice.clone(), 13., if self.problem { c.error } else { c.good }))
        }
        form = form.child(div().h(px(2.))).child(
            self.button(
                "login",
                if busy { "正在连接…" } else { cta },
                if busy || self.api.is_none() { Tone::Off } else { Tone::Primary },
                cx,
                |s, _, cx| s.submit_auth(cx),
            )
            .w_full()
            .h(px(43.)),
        );
        if login {
            form = form.child(
                row()
                    .justify_between()
                    .child(self.button("register", "注册账号", Tone::Quiet, cx, |s, _, cx| {
                        s.switch_auth(AuthMode::Register, cx)
                    }))
                    .child(self.button("forgot", "忘记密码", Tone::Quiet, cx, |s, _, cx| {
                        s.switch_auth(AuthMode::Reset, cx)
                    })),
            );
        } else {
            form = form.child(self.button("back", "返回登录", Tone::Quiet, cx, |s, _, cx| {
                s.switch_auth(AuthMode::Login, cx)
            }));
        }
        col()
            .size_full()
            .items_center()
            .justify_center()
            .gap(px(22.))
            .child(self.brand())
            .child(c.panel().w(px(410.)).p(px(36.)).child(form))
            .child(c.hint(format!("Ozon 工具箱    ·    v{}", api::VERSION)))
    }

    fn sms_field(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let seconds = self.cooldown.map_or(0, |end| end.saturating_duration_since(Instant::now()).as_secs());
        let label = if seconds > 0 { format!("{seconds} 秒后重发") } else { "获取验证码".into() };
        let tone = if seconds > 0 || self.busy.contains("sms") { Tone::Off } else { Tone::Selected };
        row()
            .gap(px(8.))
            .child(div().flex_1().min_w_0().child(self.field(Field::Sms, "短信验证码", "", 44., w, cx)))
            .child(self.button("sms", label, tone, cx, |s, _, cx| s.sms(cx)))
    }
}
