use super::*;

impl Desk {
    pub(in crate::shell::studio) fn album(
        &mut self,
        p: &Project,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        let mut grid = col().id("album").flex_1().overflow_y_scroll().gap(px(12.));
        let columns = if f32::from(w.viewport_size().width) > 1300. { 4 } else { 3 };
        let ordered = p.ordered();
        for (kind, title) in [("HERO", "商品卡图片"), ("DETAIL", "富文本详情图")] {
            let list: Vec<_> = ordered.iter().enumerate().filter(|(_, s)| s.kind == kind).collect();
            if list.is_empty() {
                continue;
            }
            grid = grid.child(
                text(format!("{title}  ·  {}", list.len()), 14., c.text).font_weight(FontWeight::SEMIBOLD),
            );
            for group in list.chunks(columns) {
                let mut line = row().w_full().gap(px(10.)).flex_shrink_0();
                for &(i, s) in group {
                    let photo = s.active().map(|a| Photo::asset(p, &a.id));
                    let preview = self.thumb(photo, 148., 197.);
                    let label = format!("{:02}  {}", i + 1, s.label());
                    line = line.child(
                        self.tap(format!("album-{i}"), label.clone(), cx, move |s, w, cx| s.pick(i, w, cx))
                            .flex_1()
                            .flex_col()
                            .gap(px(6.))
                            .py(px(5.))
                            .hover(|v| v.bg(c.soft))
                            .child(preview)
                            .child(c.hint(label).max_w(px(145.)).truncate()),
                    );
                }
                for _ in group.len()..columns {
                    line = line.child(space());
                }
                grid = grid.child(line);
            }
        }
        c.panel().p(px(14.)).gap(px(14.)).child(row().child(self.modes(cx))).child(grid)
    }
}
