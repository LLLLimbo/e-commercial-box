use super::*;
impl Desk {
    pub(in crate::shell) fn load_notices(&mut self) {
        if self.local_only() {
            return;
        }
        let api = self.api.clone().unwrap();
        let user = self.account.as_ref().unwrap().user.clone();
        let storage = self.storage.clone().unwrap();
        self.start("announcements", async move {
            let items = api.announcements().await?;
            let read =
                storage.db.list_read_announcements(&user)?.into_iter().map(|n| n.announcement_id).collect();
            Ok(Msg::Panel(Change::Notices(items, read)))
        });
    }

    pub(in crate::shell) fn next_notice(&mut self) {
        if self.modal.is_some() {
            return;
        }
        if let Some(a) = self
            .panels
            .notices
            .iter()
            .filter(|a| {
                (a.level == "urgent" || a.display_mode == "modal") && !self.panels.read.contains(&a.id)
            })
            .min_by_key(|a| (a.level != "urgent", !a.is_pinned))
        {
            self.modal = Some(Dialog::Notice(a.clone()));
        }
    }
    pub(in crate::shell) fn read_notice(&mut self, id: &str) {
        self.panels.read.insert(id.to_string());
        self.mark_read(id);
        self.next_notice()
    }
    pub(in crate::shell) fn banner(&self, cx: &Context<Self>) -> Option<Div> {
        let c = self.c;
        let a = self
            .panels
            .notices
            .iter()
            .find(|a| a.display_mode == "banner" && !self.panels.read.contains(&a.id))?;
        let (id, notice) = (a.id.clone(), a.clone());
        Some(
            row()
                .mb(px(9.))
                .rounded(px(11.))
                .px(px(10.))
                .gap(px(8.))
                .bg(c.selected)
                .child(icon(Icon::Bell, 15., c.primary))
                .child(
                    self.tap("read-banner", a.title.clone(), cx, move |s, _, cx| {
                        s.modal = Some(Dialog::Notice(notice.clone()));
                        cx.notify()
                    })
                    .flex_1()
                    .child(text(a.title.clone(), 13., c.text).truncate()),
                )
                .child(self.glyph("dismiss-banner", "关闭公告", Icon::X, cx, move |s, _, cx| {
                    s.read_notice(&id);
                    cx.notify()
                })),
        )
    }
    pub(super) fn inbox(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut content = col().gap(px(16.)).child(row().child(c.title("消息公告")).child(space()).child(
            self.glyph("reload-inbox", "刷新公告", Icon::RefreshCw, cx, |s, _, cx| {
                s.load_notices();
                cx.notify()
            }),
        ));
        if self.panels.notices.is_empty() {
            return content.child(c.hint("暂无公告"));
        }
        for a in &self.panels.notices {
            let id = a.id.clone();
            let read = self.panels.read.contains(&a.id);
            let tone = if a.level == "urgent" { c.error } else { c.text };
            content = content.child(
                col()
                    .p(px(18.))
                    .gap(px(10.))
                    .rounded(px(12.))
                    .bg(c.soft)
                    .child(
                        row()
                            .child(text(a.title.clone(), 15., tone).font_weight(FontWeight::SEMIBOLD))
                            .child(space())
                            .child(self.button(
                                format!("read-{id}"),
                                if read { "已读" } else { "标为已读" },
                                if read { Tone::Off } else { Tone::Selected },
                                cx,
                                move |s, _, cx| {
                                    s.read_notice(&id);
                                    cx.notify()
                                },
                            )),
                    )
                    .child(text(a.body_md.clone(), 14., c.text)),
            );
        }
        content
    }

    pub(super) fn open_support(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        self.route(Screen::Support, w, cx);
        self.load_support();
    }
    pub(in crate::shell) fn load_support(&mut self) {
        if self.local_only() {
            return;
        }
        self.images.retry();
        let api = self.api.clone().unwrap();
        self.start("support", async move { Ok(Msg::Panel(Change::Support(api.support().await?))) });
    }

    pub(super) fn support(&mut self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut content = col().gap(px(16.)).child(row().child(c.title("售后支持")).child(space()).child(
            self.button("reload-support", "刷新二维码", Tone::Secondary, cx, |s, w, cx| {
                s.open_support(w, cx)
            }),
        ));
        if self.panels.support.is_empty() {
            return content.child(c.hint(if self.busy.contains("support") {
                "正在加载…"
            } else {
                "暂无开放的售后群"
            }));
        }
        for group in self.panels.support.clone() {
            let open = group.join_status == "open";
            let mut line = row().gap(px(15.)).p(px(16.)).bg(c.soft).rounded(px(12.));
            if open && !group.qr_public_url.is_empty() {
                let photo = Photo::Support(group.id, group.qr_public_url);
                let mut qr = row().size(px(176.)).bg(color(0xffffff)).p(px(8.)).justify_center();
                if let Some(image) = self.load_photo(photo, 430) {
                    qr = qr.child(img(image).size_full().object_fit(ObjectFit::Contain));
                } else {
                    qr = qr.child(text("二维码加载中", 12., color(0x445268)));
                }
                line = line.child(qr);
            }
            content = content.child(line.child(
                col().gap(px(8.)).flex_1().child(c.title(group.name)).child(c.hint(group.description)).child(
                    text(if open { "开放加入" } else { "群已满" }, 13., if open { c.good } else { c.warn }),
                ),
            ));
        }
        content
    }
}
