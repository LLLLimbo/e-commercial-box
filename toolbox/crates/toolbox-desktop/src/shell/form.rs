use super::*;
use gpui_kit::component::input::{Input, InputEvent, InputState, Textarea, TextareaState};

#[derive(Clone, Debug, Hash, PartialEq, Eq)]
pub enum Field {
    Phone,
    Password,
    Sms,
    NewPassword,
    Code,
    Search,
    Title,
    Spec,
    Quantity,
    Direction,
    Member(usize),
    Count(usize),
    Unit(usize),
    Locator(usize),
    Instruction,
    Copy,
    Note,
    Answer,
}

impl Field {
    fn secret(&self) -> bool {
        matches!(self, Self::Password | Self::NewPassword)
    }
}

pub enum Control {
    Line(Entity<InputState>),
    Multi(Entity<TextareaState>),
}

pub struct Bound {
    control: Control,
    _sub: Subscription,
}
impl Bound {
    fn focus(&self, cx: &App) -> FocusHandle {
        match &self.control {
            Control::Line(e) => e.focus_handle(cx),
            Control::Multi(e) => e.focus_handle(cx),
        }
    }
    fn element(&self, key: &Field, label: String, height: f32) -> AnyElement {
        let id = SharedString::from(format!("field-{key:?}"));
        match &self.control {
            Control::Line(e) => Input::new(e).id(id).appearance(false).aria_label(label).into_any_element(),
            Control::Multi(e) => {
                Textarea::new(e).appearance(false).aria_label(label).h(px(height - 12.)).into_any_element()
            }
        }
    }
}
pub type Form = std::collections::HashMap<Field, Bound>;

impl Desk {
    pub(super) fn value(&self, key: Field, cx: &App) -> String {
        self.form
            .get(&key)
            .map(|b| match &b.control {
                Control::Line(e) => e.read(cx).value().to_string(),
                Control::Multi(e) => e.read(cx).value().to_string(),
            })
            .unwrap_or_default()
    }
    pub(super) fn typing(&self, w: &Window, cx: &App) -> bool {
        self.form.values().any(|entry| entry.focus(cx).is_focused(w))
    }

    pub(super) fn field(
        &mut self,
        key: Field,
        prompt: &str,
        value: impl Into<SharedString>,
        height: f32,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let label = prompt.to_owned();
        let item = self.form.entry(key.clone()).or_insert_with(|| {
            let name = key.clone();
            let (control, sub) = if height > 48. {
                let state = cx.new(|cx| {
                    TextareaState::new(w, cx)
                        .rows(2)
                        .soft_wrap(true)
                        .default_value(value)
                        .placeholder(label.clone())
                });
                let sub = cx.subscribe_in(&state, w, move |this, _, e: &InputEvent, w, cx| {
                    this.input(name.clone(), e, w, cx)
                });
                (Control::Multi(state), sub)
            } else {
                let state = cx.new(|cx| {
                    InputState::new(w, cx)
                        .masked(key.secret())
                        .default_value(value)
                        .placeholder(label.clone())
                });
                let sub = cx.subscribe_in(&state, w, move |this, _, e: &InputEvent, w, cx| {
                    this.input(name.clone(), e, w, cx)
                });
                (Control::Line(state), sub)
            };
            Bound { control, _sub: sub }
        });
        let handle = item.focus(cx);
        let input = item.element(&key, label, height);
        let c = self.c;
        row()
            .w_full()
            .flex_shrink_0()
            .min_w_0()
            .h(px(height))
            .rounded(px(12.))
            .bg(c.soft)
            .px(px(8.))
            .text_size(px(13.))
            .border_1()
            .overflow_hidden()
            .border_color(if handle.is_focused(w) { c.primary } else { c.line })
            .child(input)
    }

    fn input(&mut self, key: Field, event: &InputEvent, w: &mut Window, cx: &mut Context<Self>) {
        match event {
            InputEvent::PressEnter { .. } if self.screen == Screen::Auth => self.submit_auth(cx),
            InputEvent::Change => {
                let value = self.value(key.clone(), cx);
                self.change_field(key, value, w, cx);
            }
            _ => {}
        }
        cx.notify();
    }
}
