mod bar;
mod sidebar;
use super::*;

impl Desk {
    pub(super) fn workspace(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let width = f32::from(w.viewport_size().width);
        let slim = self.compact || width < 1050.;
        let side = if slim {
            58.
        } else if width < 1300. {
            184.
        } else {
            216.
        };
        let mut body = row().size_full().items_stretch().pr(px(12.)).pb(px(12.));
        if !self.focus_mode {
            body = body.child(self.sidebar(slim, width < 1300., cx).w(px(side)).flex_shrink_0());
        } else {
            body = body.pl(px(12.));
        }
        let top = self.bar(w, cx);
        let mut center = col().flex_1().h_full().child(top);
        if self.problem && !self.notice.is_empty() || !self.notice.is_empty() && self.modal.is_none() {
            center = center.child(self.alert(self.notice.clone(), self.problem, cx));
        } else if self.local_only() {
            center = center.child(self.offline_bar(cx));
        } else if let Some(msg) = self.project_errors.get(&self.book.selected)
            && self.screen == Screen::Studio
        {
            center = center.child(self.alert(msg.clone(), true, cx));
        } else if let Some(banner) = self.banner(cx).or_else(|| self.password_banner(cx)) {
            center = center.child(banner);
        }
        let page = match self.screen {
            Screen::Studio => self.studio(w, cx),
            Screen::Library => self.library(w, cx),
            _ => self.panel(w, cx),
        };
        body.child(center.child(page.flex_1().min_h_0())).bg(c.bg)
    }

    fn alert(&self, message: String, error: bool, cx: &Context<Self>) -> Div {
        let c = self.c;
        let tone = if error { c.error } else { c.good };
        let dismiss = self.glyph("dismiss", "关闭", Icon::X, cx, |s, w, cx| {
            s.root.focus(w, cx);
            s.notice.clear();
            s.project_errors.remove(&s.book.selected);
            cx.notify()
        });
        #[cfg(test)]
        let dismiss = dismiss.test_support();
        row()
            .w_full()
            .mb(px(8.))
            .rounded(px(12.))
            .bg(c.panel)
            .px(px(12.))
            .py(px(4.))
            .gap(px(10.))
            .child(icon(if error { Icon::CircleAlert } else { Icon::CircleCheck }, 16., tone))
            .child(
                text(message, 13., tone).min_w_0().flex_1().max_h(px(88.)).id("alerts").overflow_y_scroll(),
            )
            .child(dismiss)
    }

    pub(super) fn cover(&self, id: &str) -> Option<Photo> {
        if let Some(d) = self.book.drafts.get(id) {
            return Photo::source(
                d.sources.first()?,
                d.project_id.as_ref().and_then(|p| self.book.projects.get(p)),
            );
        }
        let p = self.book.projects.get(id)?;
        Some(Photo::asset(p, p.cover()?))
    }

    pub(super) fn hotkey(&mut self, e: &KeyDownEvent, w: &mut Window, cx: &mut Context<Self>) {
        let key = &e.keystroke;
        if self.typing(w, cx) {
            return;
        }
        if self.modal.is_some() {
            if key.key == "escape" {
                self.dismiss(cx);
            }
            return;
        }
        if self.screen != Screen::Studio {
            return;
        }
        match key.key.as_str() {
            "left" | "right" if !self.original_only() => {
                self.pan = Default::default();
                self.book.step(if key.key == "left" { -1 } else { 1 });
                self.form.clear();
                self.save_view();
                let ix = if self.book.draft().is_some() {
                    self.book.view().selected_source
                } else {
                    self.book.selected_index()
                };
                self.film_scroll.scroll_to_item(ix);
            }
            "space" => self.focus_mode = !self.focus_mode,
            "escape" => {
                if self.focus_mode {
                    self.focus_mode = false
                } else if self.book.layout != Mode::Single {
                    self.book.layout = Mode::Single
                } else {
                    self.book.preview = None;
                    self.zoom_step(0., cx);
                }
            }
            _ => return,
        }
        cx.stop_propagation();
        cx.notify();
    }
}
