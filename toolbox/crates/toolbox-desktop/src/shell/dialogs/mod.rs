mod export;
use super::*;
use gpui_kit::base::FocusTrapElement;
mod focus;
pub(super) use focus::DialogFocus;
use toolbox_core::models::CacheCleanupMode;

#[derive(Clone)]
pub(super) enum Dialog {
    Cancel(String),
    Delete(String),
    Logout,
    Clean(CacheCleanupMode),
    Notice(api::Announcement),
    Update,
    Export,
    Exported(usize),
}

impl Desk {
    pub(super) fn dismiss(&mut self, cx: &mut Context<Self>) {
        if let Some(Dialog::Notice(a)) = &self.modal {
            if a.level == "urgent" {
                return;
            }
            let id = a.id.clone();
            self.modal = None;
            self.read_notice(&id);
        } else {
            self.modal = None;
            self.next_notice();
        }
        cx.notify();
    }
    pub(super) fn dialog(&mut self, cx: &mut Context<Self>) -> AnyElement {
        let c = self.c;
        let dialog = self.modal.clone().unwrap();
        let body = match &dialog {
            Dialog::Export => self.export_view(cx),
            Dialog::Exported(n) => self.exported(*n, cx),
            Dialog::Update => self.update_view(cx),
            Dialog::Notice(a) => {
                let id = a.id.clone();
                col()
                    .gap(px(16.))
                    .child(c.title(a.title.clone()))
                    .child(
                        text(a.body_md.clone(), 14., c.text)
                            .id("notice-body")
                            .max_h(px(360.))
                            .overflow_y_scroll(),
                    )
                    .child(self.button("acknowledge", "我知道了", Tone::Primary, cx, move |s, _, cx| {
                        s.modal = None;
                        s.read_notice(&id);
                        cx.notify()
                    }))
            }
            _ => self.confirmation(dialog, cx),
        };
        let mut card =
            c.panel().w(px(474.)).max_h(relative(0.9)).p(px(25.)).shadow_lg().gap(px(12.)).child(body);
        if self.problem && !self.notice.is_empty() {
            card = card.child(text(self.notice.clone(), 13., c.error))
        }
        col()
            .absolute()
            .inset_0()
            .occlude()
            .bg(rgba(0x12213b66))
            .items_center()
            .justify_center()
            .id("dialog")
            .track_focus(&self.dialog_focus.container)
            .tab_stop(false)
            .role(Role::Dialog)
            .child(card)
            .focus_trap("dialog", &self.dialog_focus.container)
            .into_any_element()
    }

    fn confirmation(&self, dialog: Dialog, cx: &Context<Self>) -> Div {
        let c = self.c;
        let (title, body, label) = match &dialog {
            Dialog::Logout => {
                ("退出当前账号？", "本机草稿会保留，已提交的生成任务仍在云端继续。".into(), "退出登录")
            }
            Dialog::Cancel(_) => (
                "取消剩余任务？",
                "已生成的图片将保留，已使用和返还的额度以结算流水为准。".into(),
                "取消剩余任务",
            ),
            Dialog::Delete(id) if self.book.drafts.contains_key(id) => (
                "删除本机草稿？",
                format!("将移除“{}”的本机填写内容，原始文件保留。", self.book.name(id)),
                "删除草稿",
            ),
            Dialog::Delete(id) => (
                "删除这件作品？",
                format!(
                    "“{}”将从所有设备的作品库移除，同时清理这台设备的本机副本。该操作无法撤销。",
                    self.book.name(id)
                ),
                "删除作品",
            ),
            Dialog::Clean(mode) => {
                let Some(stats) = &self.panels.cache else { return col() };
                if *mode == CacheCleanupMode::All {
                    (
                        "清理全部本机缓存？",
                        format!(
                            "共 {} 张（{}），其中 {} 张（{}）已过期且无法重新下载。建议先导出。",
                            stats.total_count,
                            panels::bytes(stats.total_bytes),
                            stats.expired_only_count,
                            panels::bytes(stats.expired_only_bytes)
                        ),
                        "清理全部",
                    )
                } else {
                    (
                        "清理可下载的图片？",
                        format!(
                            "清理 {} 张图片（{}）。已到期的本机副本和云端作品会保留。",
                            stats.redownloadable_count,
                            panels::bytes(stats.redownloadable_bytes)
                        ),
                        "确认清理",
                    )
                }
            }
            _ => unreachable!(),
        };
        let actions = self.confirm_actions(dialog, label, cx);
        col().gap(px(16.)).child(c.title(title)).child(text(body, 14., c.text)).child(actions)
    }

    fn confirm(&mut self, action: Dialog, w: &mut Window, cx: &mut Context<Self>) {
        self.modal = None;
        match action {
            Dialog::Clean(mode) => self.cache_op(None, Some(mode)),
            Dialog::Cancel(id) => self.control(workflow::Control::Cancel, &id, cx),
            Dialog::Logout => self.logout(cx),
            Dialog::Delete(id) if self.book.drafts.contains_key(&id) => {
                self.forget(&id, false);
                if self.book.selected.is_empty() {
                    self.new_draft(w, cx);
                }
            }
            Dialog::Delete(id) => {
                let api = self.api.clone().unwrap();
                let cache = self.storage.as_ref().unwrap().cache.clone();
                let user = self.account.as_ref().unwrap().user.clone();
                self.start(format!("delete-{id}"), async move {
                    api.delete_project(&id).await?;
                    cache.remove_project(&user, &id)?;
                    Ok(Msg::Panel(panels::Change::Removed(id)))
                });
            }
            _ => {}
        }
        cx.notify()
    }

    fn update_view(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut view = col().gap(px(16.)).child(c.title(if self.panels.required {
            "需要更新客户端"
        } else {
            "发现新版本"
        }));
        if let Some(release) = &self.panels.release {
            view = view.child(c.hint(format!("v{}  →  v{}", api::VERSION, release.version))).child(
                text(release.notes.clone(), 14., c.text).id("notes").max_h(px(230.)).overflow_y_scroll(),
            );
        } else {
            view = view.child(c.hint(self.panels.update_note.clone()));
        }
        if self.panels.required {
            view = view.child(c.hint("更新前已暂停云端请求，本机草稿和缓存会保留。"));
        }
        let close = self.button(
            "postpone",
            if self.panels.required { "查看本机内容" } else { "稍后再说" },
            Tone::Secondary,
            cx,
            |s, _, cx| s.dismiss(cx),
        );
        if self.panels.managed_msi && self.panels.release.is_some() {
            return view
                .child(c.hint("此版本为所有用户安装。请使用新版 MSI 安装包升级，或联系系统管理员。"))
                .child(row().justify_end().child(close));
        }
        let busy = self.busy.contains("installer");
        let label = if busy {
            "正在下载并验证…"
        } else if self.panels.release.is_some() {
            "下载并安装"
        } else {
            "重新检查"
        };
        view.child(row().justify_end().gap(px(8.)).child(close).child(self.button(
            "install",
            label,
            if busy { Tone::Off } else { Tone::Primary },
            cx,
            |s, _, cx| s.download_update(cx),
        )))
    }

    fn confirm_actions(&self, dialog: Dialog, label: &'static str, cx: &Context<Self>) -> Div {
        let mut actions = row().gap(px(8.)).justify_end();
        if matches!(dialog, Dialog::Clean(CacheCleanupMode::All)) {
            actions = actions.child(self.button(
                "export-first",
                "查看本机作品",
                Tone::Selected,
                cx,
                |s, w, cx| {
                    s.modal = None;
                    s.open_library(Filter::Local, w, cx);
                },
            ));
        }
        actions = actions
            .child(self.button("cancel-dialog", "返回", Tone::Secondary, cx, |s, _, cx| s.dismiss(cx)))
            .child(self.button("confirm-dialog", label, Tone::Danger, cx, move |s, w, cx| {
                s.confirm(dialog.clone(), w, cx)
            }));
        actions
    }
}
