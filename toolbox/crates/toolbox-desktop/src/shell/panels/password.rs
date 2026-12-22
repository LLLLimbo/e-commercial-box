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
        let busy = self.busy.contains("password");
        let tone = if busy { Tone::Off } else { Tone::Primary };
        if self.needs_password() {
            return col()
                .max_w(px(420.))
                .gap(px(15.))
                .child(c.title("设置登录密码"))
                .child(self.field(Field::NewPassword, "新密码（8–32 位字母与数字组合）", "", 42., w, cx))
                .child(self.field(Field::ConfirmPassword, "确认新密码", "", 42., w, cx))
                .child(c.hint("首次注册后设置密码，之后也可使用手机号 + 密码直接登录。设置后无需重新登录。"))
                .child(
                    self.button("set-password", "保存密码", tone, cx, |s, _, cx| {
                        s.submit_set_password(cx)
                    }),
                );
        }
        col()
            .max_w(px(420.))
            .gap(px(15.))
            .child(c.title("修改登录密码"))
            .child(self.field(Field::Password, "原密码", "", 42., w, cx))
            .child(self.field(Field::NewPassword, "新密码（8–32 位字母与数字组合）", "", 42., w, cx))
            .child(self.field(Field::ConfirmPassword, "确认新密码", "", 42., w, cx))
            .child(c.hint("修改后将退出当前账号，请使用新密码登录。"))
            .child(
                self.button("change-password", "确认修改", tone, cx, |s, _, cx| {
                    s.submit_change_password(cx)
                }),
            )
    }

    fn validate_new_password(&mut self, new: &str, confirm: &str, cx: &mut Context<Self>) -> bool {
        let len = new.len();
        let printable = new.bytes().all(|b| (0x21..=0x7e).contains(&b));
        let has_letter = new.bytes().any(|b| b.is_ascii_alphabetic());
        let has_digit = new.bytes().any(|b| b.is_ascii_digit());
        if !(8..=32).contains(&len) || !printable || !has_letter || !has_digit {
            self.feedback("新密码需为 8–32 位可见英文字符，且同时包含字母和数字。", true);
            cx.notify();
            return false;
        }
        if new != confirm {
            self.feedback("两次输入的密码不一致。", true);
            cx.notify();
            return false;
        }
        true
    }

    fn submit_set_password(&mut self, cx: &mut Context<Self>) {
        let new = self.value(Field::NewPassword, cx);
        let confirm = self.value(Field::ConfirmPassword, cx);
        if !self.validate_new_password(&new, &confirm, cx) {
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
        if !self.validate_new_password(&new, &confirm, cx) {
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
