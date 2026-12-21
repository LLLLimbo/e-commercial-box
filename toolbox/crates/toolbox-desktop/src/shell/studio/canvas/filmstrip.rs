use super::*;

impl Desk {
    fn visible_thumb(&self, index: usize, selected: usize) -> bool {
        if index.abs_diff(selected) <= 1 {
            return true;
        }
        let Some(item) = self.film_scroll.bounds_for_item(index) else { return index < 14 };
        let area = self.film_scroll.bounds();
        let offset = self.film_scroll.offset().x;
        item.right() + offset >= area.left() - item.size.width
            && item.left() + offset <= area.right() + item.size.width
    }

    pub(super) fn filmstrip(
        &mut self,
        d: Option<&Draft>,
        p: Option<&Project>,
        total: usize,
        selected: usize,
        tight: bool,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        let (width, height) = if tight { (56., 75.) } else { (68., 90.) };
        let mut strip = row()
            .gap(px(8.))
            .id("thumbs")
            .flex_shrink_0()
            .max_w_full()
            .track_scroll(&self.film_scroll)
            .overflow_x_scroll();
        let ordered = p.map(Project::ordered).unwrap_or_default();
        for i in 0..total {
            let (photo, label) = if let Some(d) = d {
                let label = if i == 0 { "主参考图" } else { d.sources[i].reference.role.label() };
                (self.source_photo(d, i), label.to_owned())
            } else {
                let Some(s) = ordered.get(i) else { continue };
                let label = match s.image_role.as_str() {
                    "catalog_main" => "主图",
                    "rich_detail" => "详情",
                    _ => "附图",
                };
                let photo = s.active().map(|a| Photo::asset(p.unwrap(), &a.id));
                (photo, format!("{label} {:02}", i + 1))
            };
            let color = if selected == i { c.primary } else { c.sub };
            let pending = !self.local_only()
                && photo.is_none()
                && p.is_some_and(|p| self.book.runs.active(&p.id).any(|r| !r.status.waiting()));
            let frame = if pending {
                self.shimmer(format!("slot-{i}"), width, height, cx)
            } else {
                self.thumb(photo.filter(|_| self.visible_thumb(i, selected)), width, height)
            };
            strip = strip.child(
                self.tap(format!("thumb-{i}"), label.clone(), cx, move |s, w, cx| s.pick(i, w, cx))
                    .flex_col()
                    .gap(px(3.))
                    .flex_shrink_0()
                    .child(
                        div()
                            .rounded(px(11.))
                            .p(px(2.))
                            .border_2()
                            .border_color(if i == selected { color } else { transparent_black() })
                            .child(frame),
                    )
                    .child(text(label, 11.5, color)),
            );
        }
        self.film_viewport(strip)
    }

    fn film_viewport(&self, strip: impl IntoElement) -> Div {
        // GPUI applies scroll_to_item in prepaint, after the visible thumbnails were picked.
        let scroll = self.film_scroll.clone();
        let viewport = move || (scroll.offset().x, scroll.bounds().size.width);
        let rendered = viewport();
        row().justify_center().w_full().flex_shrink_0().child(strip).on_children_prepainted(move |_, w, _| {
            if rendered != viewport() {
                w.request_animation_frame();
            }
        })
    }
}
