use super::*;
use gpui_kit::base::{ReduceMotionPreference, set_reduce_motion_preference};

pub(super) fn apply(reduced: bool, cx: &mut App) {
    let preference = if reduced { ReduceMotionPreference::Reduce } else { ReduceMotionPreference::System };
    set_reduce_motion_preference(preference, cx);
}

impl Desk {
    pub(super) fn shimmer(&self, id: impl Into<SharedString>, width: f32, height: f32, cx: &App) -> Div {
        let base = self.c.canvas;
        let strength = if self.c.dark { 0.30 } else { 0.23 };
        let blue = base.blend(color(0x4285f4).opacity(strength));
        let violet = base.blend(color(0x9b72ed).opacity(strength));
        let coral = base.blend(color(0xe58175).opacity(strength));
        let slot = div().w(px(width)).h(px(height)).rounded(px(10.)).overflow_hidden().bg(linear_gradient(
            125.,
            linear_color_stop(blue, 0.),
            linear_color_stop(coral, 1.),
        ));
        if cx.reduce_motion() {
            return slot;
        }
        let pulse = Animation::new(Duration::from_millis(1900)).repeat_synced().with_max_fps(24.);
        slot.child(div().size_full().with_animation(id.into(), pulse, move |el, delta| {
            let at = 0.5 - 0.5 * (delta * std::f32::consts::TAU).cos();
            el.bg(linear_gradient(
                115.,
                linear_color_stop(violet.opacity(0.1), at * 0.68),
                linear_color_stop(violet, at * 0.68 + 0.32),
            ))
        }))
    }
}
