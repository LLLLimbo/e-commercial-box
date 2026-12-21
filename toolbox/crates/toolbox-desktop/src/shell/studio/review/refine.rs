use super::*;

impl Desk {
    pub(super) fn refine_panel(
        &mut self,
        p: &Project,
        section: &Section,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        if let Some(intent) = self.book.unresolved(&p.id, Some(&section.id)) {
            return self.pending_panel(intent, cx);
        }
        let locked = self.book.runs.locked(&p.id, &section.id)
            || self.busy.contains(&format!("refine-{}", section.id));
        let kind = if section.active().is_none() { EditMode::Replay } else { self.book.mode };
        let mut group = col().flex_shrink_0().gap(px(12.)).child(
            row()
                .gap(px(7.))
                .child(icon(Icon::WandSparkles, 16., c.primary))
                .child(text("单图精修", 14., c.text).font_weight(FontWeight::SEMIBOLD)),
        );

        let instruction = self.book.view().edits.get(&section.id).cloned().unwrap_or_default();
        if section.active().is_some() {
            group = group.child(self.refine_tabs(section, kind, cx));
        }
        if kind != EditMode::Replay {
            group = group.child(self.field(
                Field::Instruction,
                "描述希望修改的地方…",
                instruction.clone(),
                86.,
                w,
                cx,
            ));
            group = group.child(self.suggestions(cx));
        }

        if let Some(a) = section.active()
            && self.book.preview.is_some()
        {
            group = group.child(c.hint(format!("精修将基于当前版本 V{}", a.version_number)));
        }
        group.child(self.refine_button(kind, locked, instruction.trim().is_empty(), cx))
    }

    fn refine_tabs(&self, section: &Section, kind: EditMode, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut tabs = row().bg(c.soft).rounded(px(11.)).p(px(3.));
        for (mode, label) in [
            (EditMode::Repaint, "按要求修改"),
            (EditMode::Recompose, "换构图"),
            (EditMode::Replay, "重新生成"),
        ] {
            if mode == EditMode::Recompose && section.image_role != "catalog_main" {
                continue;
            }
            let active = mode == kind;
            tabs = tabs.child(
                self.switch(label, label, active, cx, move |s, _, cx| {
                    s.book.mode = mode;
                    cx.notify()
                })
                .px(px(2.))
                .flex_1()
                .child(text(label, 12., if active { c.primary } else { c.sub })),
            );
        }
        tabs
    }

    fn suggestions(&self, cx: &Context<Self>) -> Div {
        let mut chips = row().gap(px(7.));
        for label in ["暖色背景", "去掉文字"] {
            chips = chips.child(
                self.button(label, label, Tone::Secondary, cx, move |s, _, cx| {
                    let v = s.book.view_mut();
                    let value = v.edits.entry(v.section_id.clone()).or_default();
                    if !value.is_empty() {
                        value.push('，');
                    }
                    value.push_str(label);
                    s.form.remove(&Field::Instruction);
                    s.save_view();
                    cx.notify()
                })
                .h(px(29.))
                .px(px(9.))
                .text_size(px(12.)),
            );
        }
        chips
    }

    fn refine_button(&self, kind: EditMode, locked: bool, empty: bool, cx: &Context<Self>) -> ButtonControl {
        let low = self.quota.is_none_or(|q| q.available_quota < 1);
        let disabled = locked || low || (kind == EditMode::Repaint && empty);
        let label = if locked {
            "正在生成…"
        } else if low {
            "额度不足"
        } else {
            "✧   生成新版本 · 1 额度"
        };
        self.button("refine", label, if disabled { Tone::Off } else { Tone::Primary }, cx, move |s, _, cx| {
            s.book.mode = kind;
            s.refine(cx)
        })
        .h(px(40.))
        .w_full()
    }
}
