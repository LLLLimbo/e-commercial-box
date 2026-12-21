use super::*;
impl Desk {
    pub(super) fn versions(&mut self, p: &Project, s: &Section, writable: bool, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut list = col().gap(px(7.)).flex_shrink_0().child(
            row()
                .child(text("历史版本", 14., c.text).font_weight(FontWeight::SEMIBOLD))
                .child(space())
                .child(c.hint(format!("{} 个版本", s.versions.len()))),
        );
        let mut sorted = s.versions.iter().collect::<Vec<_>>();
        sorted.sort_by_key(|v| std::cmp::Reverse(v.version_number));
        for item in sorted {
            let active = s.active() == Some(item);
            let viewing = s.preview(self.book.preview.as_deref()) == Some(item);
            let id = item.id.clone();
            let name = if item.version_number == 1 { "初次生成" } else { "精修版本" };
            let caption = if active {
                "当前使用"
            } else if viewing {
                "预览中"
            } else {
                "点击预览"
            };
            let thumb = self.thumb(Some(Photo::asset(p, &id)), 36., 48.);
            list = list.child(
                self.tap(format!("version-{id}"), caption, cx, move |s, _, cx| {
                    s.book.preview = (!active).then(|| id.clone());
                    if active {
                        s.book.layout = Mode::Single;
                    }
                    cx.notify();
                })
                .w_full()
                .gap(px(11.))
                .p(px(7.))
                .flex_shrink_0()
                .when(viewing, |b| b.bg(c.soft).border_color(c.primary))
                .hover(|b| b.bg(c.soft))
                .child(thumb)
                .child(
                    col()
                        .child(text(format!("V{}    {name}", item.version_number), 13., c.text))
                        .child(c.hint(caption)),
                )
                .child(space())
                .when(active, |b| b.child(icon(Icon::Check, 16., c.primary))),
            );
        }
        if writable && self.can_apply(p, s) {
            list = list.child(self.button(
                "activate",
                "设为当前 · 免费",
                Tone::Selected,
                cx,
                |s, _, cx| s.activate(cx),
            ));
        }
        list
    }
    fn can_apply(&self, p: &Project, section: &Section) -> bool {
        self.book.preview.is_some()
            && !self.book.runs.locked(&p.id, &section.id)
            && self.book.unresolved(&p.id, Some(&section.id)).is_none()
            && !self.busy.contains(&format!("refine-{}", section.id))
    }
}
