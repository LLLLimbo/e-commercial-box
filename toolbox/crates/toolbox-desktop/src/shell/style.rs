use super::*;
use gpui_kit::component::{Theme, ThemeMode};

#[cfg(target_os = "windows")]
pub const FONT: &str = "Microsoft YaHei UI";
#[cfg(target_os = "macos")]
pub const FONT: &str = "PingFang SC";
#[cfg(not(any(target_os = "windows", target_os = "macos")))]
pub const FONT: &str = "Noto Sans CJK SC";

#[derive(Clone, Copy)]
pub struct Colors {
    pub dark: bool,
    pub bg: Hsla,
    pub panel: Hsla,
    pub canvas: Hsla,
    pub soft: Hsla,
    pub line: Hsla,
    pub text: Hsla,
    pub sub: Hsla,
    pub primary: Hsla,
    pub on_primary: Hsla,
    pub selected: Hsla,
    pub good: Hsla,
    pub warn: Hsla,
    pub error: Hsla,
}

pub fn color(v: u32) -> Hsla {
    rgb(v).into()
}
impl Colors {
    pub fn theme(name: &str, w: &mut Window, cx: &mut App) -> Self {
        let dark = name == "dark"
            || (name == "system"
                && matches!(w.appearance(), WindowAppearance::Dark | WindowAppearance::VibrantDark));
        Theme::change(if dark { ThemeMode::Dark } else { ThemeMode::Light }, Some(w), cx);
        let c = |light, d| color(if dark { d } else { light });
        Self {
            dark,
            bg: c(0xf0f4f9, 0x131314),
            panel: c(0xffffff, 0x1e1f20),
            canvas: c(0xe7edf5, 0x111316),
            soft: c(0xf4f7fb, 0x292b2f),
            line: c(0xdbe5f1, 0x383d44),
            text: c(0x14263e, 0xeff3fa),
            sub: c(0x51657f, 0xabb8cd),
            primary: c(0x1259cb, 0xa8c7fa),
            on_primary: c(0xffffff, 0x092c62),
            selected: c(0xd7e6ff, 0x233f64),
            good: c(0x08705d, 0x82d9c1),
            warn: c(0xa0440b, 0xf7c281),
            error: c(0xb3293d, 0xffa6a7),
        }
    }
    pub fn panel(self) -> Div {
        col().rounded(px(16.)).bg(self.panel).overflow_hidden()
    }
    pub fn line(self) -> Div {
        div().w_full().h(px(1.)).flex_shrink_0().bg(self.line)
    }
    pub fn hint(self, s: impl Into<SharedString>) -> Div {
        text(s, 12., self.sub)
    }
    pub fn title(self, s: impl Into<SharedString>) -> Div {
        text(s, 18., self.text).font_weight(FontWeight::SEMIBOLD)
    }
    pub fn badge(self, s: impl Into<SharedString>, c: Hsla) -> Div {
        text(s, 12., c).bg(self.soft).px(px(9.)).py(px(3.)).rounded_full().flex_shrink_0()
    }
}

pub fn col() -> Div {
    div().flex().flex_col().min_w_0().min_h_0()
}
pub fn row() -> Div {
    div().flex().flex_row().items_center().min_w_0()
}
pub fn space() -> Div {
    div().flex_1().min_w_0()
}
pub fn text(s: impl Into<SharedString>, size: f32, c: Hsla) -> Div {
    div().text_size(px(size)).text_color(c).line_height(px(size * 1.53)).child(s.into())
}
pub fn icon(i: Icon, size: f32, c: Hsla) -> Svg {
    svg().path(i.path()).size(px(size)).text_color(c).flex_shrink_0()
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Tone {
    Primary,
    Secondary,
    Quiet,
    Danger,
    Selected,
    Off,
}

type Click = Stateful<Div>;
#[cfg(not(test))]
pub(super) type ButtonControl = Click;
#[cfg(test)]
pub(super) type ButtonControl = gpui_kit::base::test_support::Observed<Click>;

impl Desk {
    pub(super) fn tap(
        &self,
        id: impl Into<SharedString>,
        label: impl Into<SharedString>,
        cx: &Context<Self>,
        cb: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) -> Click {
        let c = self.c;
        let cb = std::rc::Rc::new(cb);
        let key_cb = cb.clone();
        row()
            .id(id.into())
            .role(Role::Button)
            .aria_label(label.into())
            .tab_index(0)
            .cursor_pointer()
            .rounded(px(10.))
            .border_1()
            .border_color(transparent_black())
            .focus_visible(move |s| s.border_color(c.primary))
            .on_key_down(cx.listener(move |this, e: &KeyDownEvent, w, cx| {
                if matches!(e.keystroke.key.as_str(), "enter" | "space") {
                    cx.stop_propagation();
                    key_cb(this, w, cx)
                }
            }))
            .on_click(cx.listener(move |this, _, w, cx| {
                cx.stop_propagation();
                cb(this, w, cx)
            }))
    }
    pub(super) fn button(
        &self,
        id: impl Into<SharedString>,
        label: impl Into<SharedString>,
        tone: Tone,
        cx: &Context<Self>,
        cb: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) -> ButtonControl {
        let label = label.into();
        let c = self.c;
        let (bg, fg) = match tone {
            Tone::Primary => (c.primary, c.on_primary),
            Tone::Secondary => (c.soft, c.text),
            Tone::Selected => (c.selected, c.primary),
            Tone::Quiet => (transparent_black(), c.primary),
            Tone::Danger => (c.error, c.on_primary),
            Tone::Off => (c.soft, c.sub),
        };
        let id = id.into();
        let target = if tone == Tone::Off {
            row().id(id).role(Role::Button).aria_label(label.clone()).cursor_not_allowed()
        } else {
            self.tap(id, label.clone(), cx, cb).hover(move |s| {
                s.bg(if matches!(tone, Tone::Primary | Tone::Danger) { bg.opacity(0.89) } else { c.selected })
            })
        };
        let button = target
            .h(px(37.))
            .min_w(px(32.))
            .rounded_full()
            .justify_center()
            .gap(px(6.))
            .px(px(13.))
            .bg(bg)
            .text_color(fg)
            .text_size(px(13.))
            .font_weight(FontWeight::MEDIUM)
            .flex_shrink_0()
            .whitespace_nowrap()
            .child(label);
        #[cfg(test)]
        let button = button.test_support();
        button
    }

    pub(super) fn glyph(
        &self,
        id: &'static str,
        label: &'static str,
        i: Icon,
        cx: &Context<Self>,
        cb: impl Fn(&mut Self, &mut Window, &mut Context<Self>) + 'static,
    ) -> Click {
        self.tap(id, label, cx, cb)
            .size(px(32.))
            .rounded_full()
            .justify_center()
            .hover(|s| s.bg(self.c.soft))
            .child(icon(i, 16., self.c.sub))
    }
    pub(super) fn brand(&self) -> Div {
        let c = self.c;
        row()
            .gap(px(9.))
            .child(row().size(px(36.)).rounded(px(12.)).justify_center().bg(color(0x266bea)).child(icon(
                Icon::PawPrint,
                24.,
                color(0xffffff),
            )))
            .child(col().child(text("熊掌柜", 17., c.text).font_weight(FontWeight::BOLD)).child(text(
                "Ozon 工具箱",
                11.,
                c.sub,
            )))
    }
}
