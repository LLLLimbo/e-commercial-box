mod inbox;
mod settings;
mod updates;
mod wallet;
use super::*;
pub(super) use settings::bytes;
use toolbox_core::{
    api::{Announcement, Entry, Page, Release, Support},
    models::{CacheCleanupMode, CacheStats},
};

#[derive(Default)]
pub(super) struct Panels {
    ledger: Option<Page<Entry>>,
    notices: Vec<Announcement>,
    read: HashSet<String>,
    support: Vec<Support>,
    pub cache: Option<CacheStats>,
    pub release: Option<Release>,
    pub required: bool,
    pub managed_msi: bool,
    pub update_note: String,
    pub last_export: Option<PathBuf>,
}

pub(super) enum Change {
    Redeemed(i64),
    Ledger(Page<Entry>),
    Notices(Vec<Announcement>, HashSet<String>),
    Support(Vec<Support>),
    Cache(CacheStats, HashSet<String>, Option<String>),
    Update(Option<Release>, bool),
    UpdateUnavailable(bool),
    Installer(PathBuf),
    LoggedOut,
    PasswordChanged,
    Removed(String),
    Export(PathBuf, usize),
}

impl Desk {
    pub(in crate::shell) fn panel(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let tabs = self.panel_tabs(cx);
        let content = match self.screen {
            _ if self.local_only() && self.screen != Screen::Settings => {
                col().gap(px(12.)).child(c.title("此功能需要联网")).child(c.hint("重新连接后即可使用。"))
            }
            Screen::Wallet => self.wallet(w, cx),
            Screen::Password => self.password(w, cx),
            Screen::Inbox => self.inbox(cx),
            Screen::Support => self.support(cx),
            _ => self.settings(cx),
        };
        c.panel().p(px(26.)).child(
            row()
                .items_stretch()
                .flex_1()
                .min_h_0()
                .gap(px(26.))
                .child(tabs)
                .child(div().w(px(1.)).bg(c.line))
                .child(
                    col()
                        .flex_1()
                        .id(SharedString::from(format!("panel-{:?}", self.screen)))
                        .overflow_y_scroll()
                        .pr(px(10.))
                        .child(content.flex_shrink_0()),
                ),
        )
    }

    pub(in crate::shell) fn panel_done(&mut self, change: Change, w: &mut Window, cx: &mut Context<Self>) {
        match change {
            Change::Redeemed(amount) => {
                self.form.remove(&Field::Code);
                self.feedback(format!("兑换成功，已增加 {amount} 额度。"), false);
                self.refresh_quota();
                self.load_ledger(1);
            }
            Change::Ledger(page) => self.panels.ledger = Some(page),
            Change::Notices(items, ids) => {
                self.panels.read.extend(ids);
                self.panels.notices = items;
                self.next_notice();
            }
            Change::Support(groups) => self.panels.support = groups,
            Change::Cache(stats, ids, msg) => {
                self.panels.cache = Some(stats);
                self.book.cached = ids;
                if let Some(note) = msg {
                    self.images.clear(w, cx);
                    self.feedback(note, false);
                }
            }
            Change::Update(value, manual) => self.update_checked(value, manual),
            Change::UpdateUnavailable(manual) => {
                self.panels.release = None;
                self.panels.update_note = "暂时无法检查更新，请稍后再试。".into();
                if manual && self.modal.is_none() {
                    self.feedback(self.panels.update_note.clone(), true);
                }
            }
            Change::Installer(path) => self.install(path, cx),
            Change::LoggedOut => self.signed_out(w, cx),
            Change::PasswordChanged => {
                self.signed_out(w, cx);
                self.feedback("密码已修改，请重新登录。", false);
            }
            Change::Removed(id) => {
                self.forget(&id, true);
                self.images.clear(w, cx);
                self.feedback("作品及本机副本已删除。", false);
                if self.book.selected.is_empty() {
                    self.new_draft(w, cx);
                }
            }
            Change::Export(path, n) => {
                self.panels.last_export = Some(path);
                self.modal = Some(Dialog::Exported(n));
            }
        }
    }

    pub(in crate::shell) fn logout(&mut self, cx: &mut Context<Self>) {
        let api = self.api.clone().unwrap();
        self.start("logout", async move {
            api.logout().await?;
            Ok(Msg::Panel(Change::LoggedOut))
        });
        cx.notify();
    }

    fn password(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        col()
            .max_w(px(420.))
            .gap(px(15.))
            .child(c.title("修改登录密码"))
            .child(self.field(Field::Password, "原密码", "", 42., w, cx))
            .child(self.field(Field::NewPassword, "新密码", "", 42., w, cx))
            .child(c.hint("修改后将退出当前账号，请使用新密码登录。"))
            .child(self.button("change-password", "确认修改", Tone::Primary, cx, |s, _, cx| {
                let old = s.value(Field::Password, cx);
                let new = s.value(Field::NewPassword, cx);
                let api = s.api.clone().unwrap();
                s.start("password", async move {
                    api.change_password(&old, &new).await?;
                    api.logout().await?;
                    Ok(Msg::Panel(Change::PasswordChanged))
                });
                cx.notify()
            }))
    }

    fn panel_tabs(&self, cx: &Context<Self>) -> Div {
        let mut tabs = col().w(px(168.)).gap(px(8.)).flex_shrink_0();
        for (screen, label) in [
            (Screen::Settings, "通用设置"),
            (Screen::Wallet, "额度中心"),
            (Screen::Inbox, "消息公告"),
            (Screen::Support, "售后支持"),
            (Screen::Password, "修改密码"),
        ] {
            let tone = if self.screen == screen { Tone::Selected } else { Tone::Secondary };
            tabs = tabs.child(
                self.button(format!("panel-{label}"), label, tone, cx, move |s, w, cx| match screen {
                    Screen::Settings => s.open_settings(w, cx),
                    Screen::Wallet => s.open_wallet(w, cx),
                    Screen::Support => s.open_support(w, cx),
                    Screen::Inbox => {
                        s.route(screen, w, cx);
                        s.load_notices();
                    }
                    _ => s.route(screen, w, cx),
                })
                .w_full()
                .h(px(42.)),
            );
        }
        tabs = tabs.child(space()).child(self.button(
            "logout",
            "退出登录",
            Tone::Secondary,
            cx,
            |s, _, cx| {
                s.modal = Some(Dialog::Logout);
                cx.notify()
            },
        ));
        tabs
    }
}
