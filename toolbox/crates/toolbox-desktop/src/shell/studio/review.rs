mod refine;
mod versions;
use super::*;

impl Desk {
    pub(super) fn review(
        &mut self,
        p: &Project,
        run: Option<&Run>,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        let writable = !self.local_only() && p.writable(Utc::now());
        let mut body = col().id("review-panel").flex_1().gap(px(12.)).pr(px(2.)).overflow_y_scroll();
        if let Some(r) = run
            && !self.local_only()
        {
            body = self.run_details(body, r, writable, cx);
        }
        if self.local_only() {
            body = body.child(c.hint("本机预览 · 重新连接后可精修和切换生效版本。"));
        } else if !writable {
            body =
                body.child(text("云端已到期", 15., c.warn)).child(c.hint("保存在本机的图片仍可查看和导出。"));
        } else if p.expires_at - Utc::now() <= chrono::Duration::hours(48) {
            body = body.child(text("云端即将到期，建议立即导出", 12., c.warn));
        }
        if let Some(section) = p.section(&self.book.view().section_id) {
            body = body.child(self.image_meta(p, section));
            if writable {
                body = body.child(c.line()).child(self.refine_panel(p, section, w, cx));
            }
            if !section.versions.is_empty() {
                body = body.child(c.line()).child(self.versions(p, section, writable, cx));
            }
        } else if writable && run.is_none() && !p.assets.is_empty() {
            let draft = p.as_draft();
            body = body
                .child(c.title("商品资料"))
                .child(c.hint("已保存原图，可以继续编辑并提交生成。"))
                .child(self.button("to-draft", "继续编辑", Tone::Selected, cx, move |s, w, cx| {
                    s.book.add_draft(draft.clone());
                    s.select(&draft.id, w, cx);
                    s.save_draft();
                }));
        }
        body = body.child(c.line()).child(self.references(p));
        if let Some(r) = run
            && !r.status.active()
        {
            let text = if self.busy.contains("quota") || r.images.iter().any(|i| i.state == "uncertain") {
                "正在核对额度".into()
            } else {
                format!("本次实扣 {} 额度  ·  查看流水", r.deducted_quota)
            };
            body = body.child(self.button("ledger", text, Tone::Quiet, cx, |s, w, cx| s.open_wallet(w, cx)));
        }
        c.panel().p(px(20.)).child(body)
    }

    fn image_meta(&self, p: &Project, s: &Section) -> Div {
        let c = self.c;
        let count = p.sections.len();
        let ix = self.book.selected_index() + 1;
        let mut info = col().flex_shrink_0().gap(px(6.)).child(
            row()
                .child(c.title(s.label()).flex_1().truncate())
                .child(c.badge(format!("{ix:02} / {count:02}"), c.sub)),
        );
        if let Some(a) = s.preview(self.book.preview.as_deref()) {
            let ratio = if a.ratio_valid { "3:4" } else { "请核对比例" };
            info = info.child(text(
                format!("{} × {} px    ·    {ratio}    ·    俄语", a.width, a.height),
                12.,
                if a.ratio_valid { c.sub } else { c.warn },
            ));
            if self.images.failed(&a.id) && !self.local_only() && p.writable(Utc::now()) {
                info = info.child(text("生成成功，尚未保存到本机", 12., c.warn));
            }
        } else if let Some(im) =
            self.book.runs.for_project(&p.id).flat_map(|r| &r.images).find(|i| i.section_id == s.id)
        {
            info = info.child(c.hint(match (im.state.as_str(), im.no_charge) {
                ("failed", true) => "生成失败 · 未扣费",
                ("failed", _) => "生成失败",
                ("uncertain", _) => "正在核对额度",
                _ => "等待出图",
            }));
        }
        info
    }

    fn references(&mut self, p: &Project) -> Div {
        let c = self.c;
        let sources = p
            .assets
            .iter()
            .filter(|a| matches!(a.kind.as_str(), "source_ref" | "source_main"))
            .collect::<Vec<_>>();
        let mut thumbs = row().gap(px(7.)).flex_wrap();
        for a in &sources {
            thumbs = thumbs.child(self.thumb(Some(Photo::asset(p, &a.id)), 44., 58.));
        }
        col()
            .flex_shrink_0()
            .gap(px(10.))
            .child(
                row()
                    .child(text("参考图", 14., c.text).font_weight(FontWeight::MEDIUM))
                    .child(space())
                    .child(c.hint(format!("{} 张", sources.len()))),
            )
            .child(thumbs)
    }

    fn run_details(
        &self,
        mut body: Stateful<Div>,
        r: &Run,
        writable: bool,
        cx: &Context<Self>,
    ) -> Stateful<Div> {
        let c = self.c;
        let tone = if r.failures() > 0 { c.warn } else { c.good };
        if r.status.active() {
            body = body.child(
                row()
                    .flex_shrink_0()
                    .child(icon(Icon::Sparkles, 17., c.primary))
                    .gap(px(8.))
                    .child(text(r.label(), 14., c.primary))
                    .child(space())
                    .child(self.button("cancel-run", "取消", Tone::Quiet, cx, {
                        let id = r.id.clone();
                        move |s, _, cx| {
                            s.modal = Some(Dialog::Cancel(id.clone()));
                            cx.notify()
                        }
                    })),
            );
        } else if r.status != Status::Completed {
            body = body.child(text(r.label(), 14., tone));
            if r.can_resume() && writable {
                let id = r.id.clone();
                body =
                    body.child(self.button("resume", "恢复任务", Tone::Selected, cx, move |s, _, cx| {
                        s.control(Control::Resume, &id, cx)
                    }));
            }
        }
        body
    }
}
