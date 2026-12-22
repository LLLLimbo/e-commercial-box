use super::*;

impl Desk {
    pub(in crate::shell) fn needs_password(&self) -> bool {
        self.profile.as_ref().is_some_and(|p| !p.has_password)
    }

    pub(in crate::shell) fn password_banner(&self, cx: &Context<Self>) -> Option<Div> {
        if self.local_only()
            || self.password_banner_dismissed
            || !self.needs_password()
            || self.screen == Screen::Password
        {
            return None;
        }
        let c = self.c;
        let dismiss = self.glyph("dismiss-password-banner", "暂不提醒", Icon::X, cx, |s, _, cx| {
            s.password_banner_dismissed = true;
            cx.notify();
        });
        #[cfg(test)]
        let dismiss = dismiss.test_support();
        Some(
            row()
                .mb(px(9.))
                .rounded(px(11.))
                .px(px(10.))
                .py(px(4.))
                .gap(px(8.))
                .bg(c.selected)
                .child(icon(Icon::CircleAlert, 15., c.primary))
                .child(
                    text("还未设置登录密码，设置后可使用手机号 + 密码直接登录。", 13., c.text)
                        .flex_1()
                        .truncate(),
                )
                .child(self.button("setup-password-cta", "立即设置", Tone::Primary, cx, |s, w, cx| {
                    s.route(Screen::Password, w, cx);
                }))
                .child(dismiss),
        )
    }

    pub(super) fn password(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        if self.needs_password() {
            return col()
                .max_w(px(420.))
                .gap(px(15.))
                .child(c.title("设置登录密码"))
                .child(self.field(Field::NewPassword, "新密码（至少 8 位，含两类字符）", "", 42., w, cx))
                .child(self.field(Field::ConfirmPassword, "确认新密码", "", 42., w, cx))
                .child(c.hint("首次注册后设置密码，之后也可使用手机号 + 密码直接登录。设置后无需重新登录。"))
                .child(self.button("set-password", "保存密码", Tone::Primary, cx, |s, _, cx| {
                    s.submit_set_password(cx)
                }));
        }
        col()
            .max_w(px(420.))
            .gap(px(15.))
            .child(c.title("修改登录密码"))
            .child(self.field(Field::Password, "原密码", "", 42., w, cx))
            .child(self.field(Field::NewPassword, "新密码", "", 42., w, cx))
            .child(self.field(Field::ConfirmPassword, "确认新密码", "", 42., w, cx))
            .child(c.hint("修改后将退出当前账号，请使用新密码登录。"))
            .child(self.button("change-password", "确认修改", Tone::Primary, cx, |s, _, cx| {
                s.submit_change_password(cx)
            }))
    }

    fn submit_set_password(&mut self, cx: &mut Context<Self>) {
        let new = self.value(Field::NewPassword, cx);
        let confirm = self.value(Field::ConfirmPassword, cx);
        if new.chars().count() < 8 {
            self.feedback("新密码至少需要 8 位。", true);
            cx.notify();
            return;
        }
        if new != confirm {
            self.feedback("两次输入的密码不一致。", true);
            cx.notify();
            return;
        }
        let api = self.api.clone().unwrap();
        self.start("password", async move {
            api.set_password(&new).await?;
            Ok(Msg::Panel(Change::PasswordSet))
        });
        cx.notify();
    }

    fn submit_change_password(&mut self, cx: &mut Context<Self>) {
        let old = self.value(Field::Password, cx);
        let new = self.value(Field::NewPassword, cx);
        let confirm = self.value(Field::ConfirmPassword, cx);
        if old.is_empty() {
            self.feedback("请输入原密码。", true);
            cx.notify();
            return;
        }
        if new != confirm {
            self.feedback("两次输入的新密码不一致。", true);
            cx.notify();
            return;
        }
        let api = self.api.clone().unwrap();
        self.start("password", async move {
            api.change_password(&old, &new).await?;
            api.logout().await?;
            Ok(Msg::Panel(Change::PasswordChanged))
        });
        cx.notify();
    }
}
