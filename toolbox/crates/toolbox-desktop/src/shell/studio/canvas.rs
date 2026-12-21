mod album;
mod filmstrip;
use super::*;

impl Desk {
    pub(in crate::shell) fn original_only(&self) -> bool {
        let Some(p) = self.book.project() else { return false };
        let waiting = self.book.runs.latest(&p.id).is_none_or(|r| r.status == Status::WaitingInput);
        waiting
            && !p.sections.iter().any(|s| s.active().is_some())
            && p.assets.iter().any(|a| a.kind == "source_main")
    }
    pub(super) fn canvas(
        &mut self,
        d: Option<&Draft>,
        p: Option<&Project>,
        run: Option<&Run>,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        let original = self.original_only();
        let selected =
            if d.is_some() { self.book.view().selected_source } else { self.book.selected_index() };
        let total = if original {
            1
        } else {
            d.map(|d| d.sources.len()).or_else(|| p.map(|p| p.sections.len())).unwrap_or(0)
        };
        let tight = f32::from(w.viewport_size().height) < 800.;
        let mut card = c.panel().p(px(if tight { 10. } else { 14. })).gap(px(12.));
        let top = self.canvas_header(d.is_some(), total, selected, cx);
        card = card.child(top);
        let content = if let Some(d) = d {
            self.source_photo(d, selected)
        } else if original {
            p.and_then(|p| p.assets.iter().find(|a| a.kind == "source_main").map(|a| Photo::asset(p, &a.id)))
        } else {
            p.and_then(|p| {
                self.book.section()?.preview(self.book.preview.as_deref()).map(|a| Photo::asset(p, &a.id))
            })
        };
        let zoom = self.book.view().zoom;
        let body = if let Some(photo) = content {
            if self.book.layout == Mode::Compare
                && let Some(p) = p
                && let Some(a) = self.book.section().and_then(Section::active)
            {
                self.compare(photo, Photo::asset(p, &a.id), a.version_number, zoom, cx)
            } else {
                self.image_controls(photo, zoom, total, selected, cx)
            }
        } else if d.is_some() {
            self.empty(cx)
        } else {
            self.wait_card(run, cx)
        };
        card = card.child(body);
        if total > 0 && !original && !self.focus_mode {
            card = card.child(self.filmstrip(d, p, total, selected, tight, cx));
        }
        card
    }

    fn source_photo(&self, d: &Draft, i: usize) -> Option<Photo> {
        Photo::source(d.sources.get(i)?, d.project_id.as_ref().and_then(|id| self.book.projects.get(id)))
    }

    fn canvas_header(&self, creating: bool, total: usize, selected: usize, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut top = row().h(px(34.)).flex_shrink_0().gap(px(6.));
        if creating {
            top = top.child(text("商品素材", 14., c.text).font_weight(FontWeight::SEMIBOLD)).child(space());
            if total > 0 {
                top =
                    top.child(self.button("import-more", "＋ 添加图片", Tone::Quiet, cx, |s, w, cx| {
                        s.choose_sources(None, w, cx)
                    }));
            }
        } else if self.original_only() {
            top = top.child(text("主参考图", 14., c.text).font_weight(FontWeight::SEMIBOLD)).child(space());
        } else {
            top = top.child(self.modes(cx)).child(space());
            if total > 0 {
                top = top.child(c.hint(format!("{:02} / {total:02}", selected + 1)));
            }
        }
        if total > 0 {
            top = top
                .child(self.glyph("minus", "缩小", Icon::ZoomOut, cx, |s, _, cx| s.zoom_step(-0.25, cx)))
                .child(
                    self.tap("scale", "适应窗口", cx, |s, _, cx| s.zoom_step(0., cx))
                        .child(c.hint(format!("{}%", (self.book.view().zoom * 100.) as i32))),
                )
                .child(self.glyph("plus", "放大", Icon::ZoomIn, cx, |s, _, cx| s.zoom_step(0.25, cx)))
                .child(self.glyph("maximize", "大图预览", Icon::Maximize, cx, |s, w, cx| {
                    s.focus_mode = !s.focus_mode;
                    s.root.focus(w, cx);
                    cx.notify()
                }));
        }
        top
    }

    fn image_controls(
        &mut self,
        photo: Photo,
        zoom: f32,
        total: usize,
        selected: usize,
        cx: &Context<Self>,
    ) -> Div {
        let c = self.c;
        let mut picture = self.picture(photo, zoom, cx);
        if total > 1 {
            for (next, arrow, label) in
                [(false, Icon::ChevronLeft, "上一张"), (true, Icon::ChevronRight, "下一张")]
            {
                let index = if next { (selected + 1) % total } else { (selected + total - 1) % total };
                picture = picture.child(
                    self.glyph(label, label, arrow, cx, move |s, w, cx| s.pick(index, w, cx))
                        .absolute()
                        .top(relative(0.47))
                        .when(next, |b| b.right(px(12.)))
                        .when(!next, |b| b.left(px(12.)))
                        .shadow_sm()
                        .bg(c.panel),
                );
            }
        }
        picture
    }

    fn compare(&mut self, photo: Photo, active: Photo, version: u32, zoom: f32, cx: &Context<Self>) -> Div {
        let c = self.c;
        let older = self
            .book
            .section()
            .and_then(|s| s.preview(self.book.preview.as_deref()))
            .map_or(0, |a| a.version_number);
        row()
            .flex_1()
            .min_h_0()
            .items_stretch()
            .gap(px(10.))
            .child(
                col()
                    .flex_1()
                    .items_center()
                    .gap(px(8.))
                    .child(c.badge(format!("预览 V{older}"), c.sub))
                    .child(self.picture(photo, zoom, cx)),
            )
            .child(
                col()
                    .flex_1()
                    .items_center()
                    .gap(px(8.))
                    .child(c.badge(format!("当前 V{version}"), c.primary))
                    .child(self.picture(active, zoom, cx)),
            )
    }
}
