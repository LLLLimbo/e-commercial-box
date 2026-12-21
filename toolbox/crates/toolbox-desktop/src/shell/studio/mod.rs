mod canvas;
mod create;
mod review;
mod waiting;
use super::*;
use chrono::Utc;
use toolbox_core::project::{Member, Role as Use, Sale, Section};
use workflow::Control;

impl Desk {
    pub(in crate::shell) fn studio(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let narrow = f32::from(w.viewport_size().width) < 1300.;
        let d = self.book.draft().cloned();
        let p = self.book.project().cloned();
        let mut row = row().w_full().items_stretch().gap(px(12.));
        let id = self.book.selected.clone();
        let waiting = self.book.runs.waiting(&id).filter(|_| !self.local_only()).cloned();
        let run = self.book.runs.latest(&id).filter(|_| !self.local_only()).cloned();
        let canvas = if let Some(r) = &waiting
            && r.status == Status::WaitingPrompts
        {
            self.copy_list(r, cx)
        } else if self.book.layout == Mode::Set
            && !self.original_only()
            && let Some(p) = &p
        {
            self.album(p, w, cx)
        } else {
            self.canvas(d.as_ref(), p.as_ref(), run.as_ref(), w, cx)
        };
        row = row.child(canvas.flex_1());
        if self.focus_mode {
            return row;
        }
        let right = if let Some(d) = d {
            self.create(&d, w, cx)
        } else if let Some(r) = waiting {
            self.waiting(&r, w, cx)
        } else if let Some(p) = p {
            self.review(&p, run.as_ref(), w, cx)
        } else {
            c.panel().p(px(20.)).child(c.hint("正在同步商品资料…"))
        };
        row.child(right.w(px(if narrow { 300. } else { 320. })).flex_shrink_0())
    }

    pub(super) fn switch(
        &self,
        id: impl Into<SharedString>,
        label: impl Into<SharedString>,
        active: bool,
        cx: &Context<Self>,
        cb: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) -> Stateful<Div> {
        let c = self.c;
        self.tap(id, label.into(), cx, cb)
            .justify_center()
            .h(px(29.))
            .px(px(11.))
            .rounded(px(9.))
            .when(active, |b| b.bg(c.panel).shadow_xs())
            .hover(|b| b.bg(c.selected))
    }

    pub(super) fn modes(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut tabs = row().bg(c.soft).rounded(px(12.)).p(px(3.));
        for (mode, label) in [(Mode::Single, "单张"), (Mode::Set, "整套"), (Mode::Compare, "对比")] {
            let active = self.book.layout == mode;
            let can_compare = self.book.section().is_some_and(|s| s.versions.len() > 1);
            tabs = tabs.child(
                self.switch(format!("mode-{label}"), label, active, cx, move |s, _, cx| {
                    if mode == Mode::Compare && !can_compare {
                        s.feedback("这张图有两个版本后就能对比。", false);
                    } else {
                        s.book.layout = mode;
                        if mode == Mode::Compare && s.book.preview.is_none() {
                            s.book.preview = s.book.section().and_then(|sec| {
                                sec.versions
                                    .iter()
                                    .rev()
                                    .find(|a| Some(&a.id) != sec.current_asset_id.as_ref())
                                    .map(|a| a.id.clone())
                            });
                        }
                    }
                    cx.notify();
                })
                .child(text(label, 12., if active { c.primary } else { c.sub })),
            );
        }
        tabs
    }

    pub(super) fn empty(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        col()
            .flex_1()
            .items_center()
            .justify_center()
            .gap(px(14.))
            .rounded(px(13.))
            .bg(c.canvas)
            .child(row().size(px(72.)).rounded(px(22.)).bg(c.panel).justify_center().child(icon(
                Icon::Images,
                34.,
                c.primary,
            )))
            .child(c.title("添加商品图片"))
            .child(text("拖入商品图，或从剪贴板粘贴", 14., c.sub))
            .child(
                self.button("pick-files", "选择图片", Tone::Primary, cx, |s, w, cx| {
                    s.choose_sources(None, w, cx)
                })
                .h(px(42.))
                .px(px(30.)),
            )
            .child(c.hint("支持 PNG、JPEG、WebP  ·  每张最多 20 MB，合计 300 MB"))
    }

    pub(super) fn wait_card(&self, run: Option<&Run>, cx: &Context<Self>) -> Div {
        let c = self.c;
        let status = run.map(Run::label).unwrap_or_else(|| "等待生成".into());
        let mut card = col()
            .flex_1()
            .bg(c.canvas)
            .rounded(px(12.))
            .items_center()
            .justify_center()
            .gap(px(14.))
            .child(icon(Icon::Sparkles, 34., c.primary))
            .child(c.title(status));
        if let Some(r) = run {
            if r.status.active() && !r.status.waiting() {
                card = card
                    .child(self.shimmer("generating", 186., 6., cx))
                    .child(c.hint("可以切换商品，完成的图片会自动出现在这里。"));
            } else if r.ready() > 0 {
                card = card.child(c.hint("已完成的图片可在下方查看。"));
            }
        }
        card
    }

    pub(super) fn picture(&mut self, photo: Photo, scale: f32, cx: &Context<Self>) -> Div {
        let c = self.c;
        let id = photo.id();
        let image = self.load_photo(photo, if scale > 1.01 { 4096 } else { 1500 });
        let mut card = col()
            .flex_1()
            .h_full()
            .w_full()
            .items_center()
            .justify_center()
            .rounded(px(12.))
            .overflow_hidden()
            .bg(c.canvas);
        if let Some(image) = image {
            card = card.child(self.zoom_image(image, scale, cx));
        } else if self.images.failed(&id) {
            card = self.missing_picture(card, &id, cx);
        } else {
            card = card.child(c.hint("正在载入图片…"))
        }
        card
    }

    fn missing_picture(&self, mut card: Div, id: &str, cx: &Context<Self>) -> Div {
        let c = self.c;
        let local = id.starts_with("file:");
        let expired = self.book.project().is_some_and(|p| !p.writable(Utc::now()));
        let msg = if local {
            "找不到原图，请重新定位"
        } else if self.local_only() {
            "这张图未保存在本机"
        } else if expired {
            "云端已到期，本机没有副本"
        } else {
            "生成成功，尚未保存到本机"
        };
        card = card.gap(px(14.)).child(icon(Icon::ImageOff, 28., c.sub)).child(c.hint(msg));
        if local {
            card = card.child(self.button("relocate", "重新定位", Tone::Selected, cx, |s, w, cx| {
                s.choose_sources(Some(s.book.view().selected_source), w, cx)
            }));
        } else if self.local_only() {
            card = card.child(c.hint("可以查看已缓存的其他图片。"));
        } else if !expired {
            card =
                card.child(self.button("retry-download", "重新下载", Tone::Selected, cx, |s, _, cx| {
                    s.images.retry();
                    cx.notify()
                }));
        } else {
            card = card.child(c.hint("请在保存过这张图的设备上查看，或新建商品。"))
        }
        card
    }
}
