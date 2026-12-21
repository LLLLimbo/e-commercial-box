use super::*;

impl Desk {
    pub(super) fn copy_list(&mut self, run: &Run, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut list = col().flex_1().gap(px(10.)).id("copy-list").overflow_y_scroll();
        for (i, section) in run.sections.iter().enumerate() {
            let active = self.book.view().section_id == section.id;
            let copy = self
                .book
                .view()
                .copy
                .iter()
                .find(|p| p.section_id == section.id)
                .map(|p| p.editable_copy.clone())
                .unwrap_or_else(|| section.editable_copy.clone());
            let mut row_ = self
                .tap(format!("copy-{i}"), section.label(), cx, move |s, w, cx| s.pick(i, w, cx))
                .gap(px(15.))
                .flex_shrink_0()
                .p(px(14.))
                .rounded(px(12.))
                .items_start()
                .bg(if active { c.soft } else { c.panel })
                .border_color(if active { c.primary } else { c.line })
                .hover(|b| b.bg(c.soft))
                .child(c.badge(format!("{:02}", i + 1), c.primary));
            let mut body = col()
                .flex_1()
                .gap(px(5.))
                .child(text(section.label(), 15., c.text).font_weight(FontWeight::SEMIBOLD));
            if !section.buyer_question.is_empty() {
                body = body.child(c.hint(format!("买家关心  {}", section.buyer_question)))
            }
            if !section.objective.is_empty() {
                body = body.child(c.hint(format!("画面目标  {}", section.objective)))
            }
            let mut refs = row().gap(px(6.)).flex_wrap();
            for id in &section.reference_asset_ids {
                let photo = self.book.project().map(|p| Photo::asset(p, id));
                refs = refs.child(self.thumb(photo, 34., 45.));
            }
            if !copy.is_empty() {
                body = body.child(text(copy, 14., c.primary));
            }
            row_ = row_.child(body).child(refs.max_w(px(130.)));
            list = list.child(row_);
        }
        c.panel().p(px(20.)).gap(px(14.)).child(c.title("确认俄语文案")).child(list)
    }
    pub(super) fn waiting(&mut self, run: &Run, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let id = run.id.clone();
        let busy = self.busy.contains(&format!("control-{id}"));
        let mut body = col().id("waiting-panel").flex_1().overflow_y_scroll().gap(px(12.));
        let can_submit = if run.status == Status::WaitingInput {
            body = body.child(c.title("补充商品资料"));
            for q in &run.missing_fields {
                body = body.child(text(q.question.clone(), 14., c.text));
            }
            body = body.child(self.field(
                Field::Answer,
                "请按实际商品情况填写",
                self.book.view().answer.clone(),
                148.,
                w,
                cx,
            ));
            let skip = id.clone();
            body = body.child(self.button(
                "skip",
                "按现有资料继续",
                if busy { Tone::Off } else { Tone::Secondary },
                cx,
                move |s, _, cx| s.control(Control::Answer(String::new(), true), &skip, cx),
            ));
            !self.book.view().answer.trim().is_empty()
        } else {
            let page =
                self.book.view().copy.iter().find(|p| p.section_id == self.book.view().section_id).cloned();
            if let Some(page) = page {
                body = body
                    .child(c.title(format!("第 {} 张", self.book.selected_index() + 1)))
                    .child(text("俄语文案", 13., c.text))
                    .child(self.field(Field::Copy, "图片上的俄语文字", page.editable_copy, 168., w, cx))
                    .child(text("画面要求", 13., c.text))
                    .child(self.field(
                        Field::Note,
                        "可选，补充这张图的画面要求",
                        page.user_override_note,
                        100.,
                        w,
                        cx,
                    ));
                true
            } else {
                body = body.child(c.hint("正在加载文案…"));
                false
            }
        };
        for warning in &run.content_warnings {
            body = body.child(text(warning.clone(), 12., c.warn));
        }
        self.waiting_actions(body, run, busy, can_submit, cx)
    }

    fn waiting_actions(
        &self,
        body: Stateful<Div>,
        run: &Run,
        busy: bool,
        can_submit: bool,
        cx: &Context<Self>,
    ) -> Div {
        let id = run.id.clone();
        let c = self.c;
        let tone = if !busy && can_submit { Tone::Primary } else { Tone::Off };
        let answer = run.status == Status::WaitingInput;
        let cancel = id.clone();
        c.panel()
            .p(px(20.))
            .gap(px(12.))
            .child(body)
            .child(c.hint(format!("已冻结 {} 额度，继续不会再次冻结", run.reserved_quota)))
            .child(
                self.button(
                    "confirm",
                    if answer { "提交补充资料" } else { "确认并生成" },
                    tone,
                    cx,
                    move |s, _, cx| {
                        let v = s.book.view();
                        let cmd = if answer {
                            Control::Answer(v.answer.clone(), false)
                        } else {
                            Control::Confirm(v.copy.clone())
                        };
                        s.control(cmd, &id, cx)
                    },
                )
                .w_full()
                .h(px(42.)),
            )
            .child(self.button("cancel-wait", "取消任务", Tone::Quiet, cx, move |s, _, cx| {
                s.modal = Some(Dialog::Cancel(cancel.clone()));
                cx.notify()
            }))
    }
}
