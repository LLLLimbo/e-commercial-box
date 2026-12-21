use super::*;
use std::{cell::Cell, rc::Rc};

#[derive(Default)]
pub(super) struct Pan {
    pointer: Option<Point<Pixels>>,
    offset: Point<Pixels>,
    frame: Rc<Cell<Size<Pixels>>>,
}

pub(super) fn limit_offset(
    frame: Size<Pixels>,
    ratio: f32,
    scale: f32,
    value: Point<Pixels>,
) -> Point<Pixels> {
    let (w, h) = (f32::from(frame.width), f32::from(frame.height));
    let limit_x = ((h * ratio).min(w) * scale - w).max(0.) * 0.5;
    let limit_y = ((w / ratio).min(h) * scale - h).max(0.) * 0.5;
    point(px(f32::from(value.x).clamp(-limit_x, limit_x)), px(f32::from(value.y).clamp(-limit_y, limit_y)))
}

impl Desk {
    pub(super) fn zoom_image(&self, image: Arc<RenderImage>, scale: f32, cx: &Context<Self>) -> Div {
        let source = image.size(0);
        let ratio = i32::from(source.width).max(1) as f32 / i32::from(source.height).max(1) as f32;
        let frame = self.pan.frame.clone();
        let offset = limit_offset(frame.get(), ratio, scale, self.pan.offset);
        let picture = img(image)
            .w(relative(scale))
            .h(relative(scale))
            .flex_shrink_0()
            .left(offset.x)
            .top(offset.y)
            .object_fit(ObjectFit::Contain)
            .rounded(px(10.));
        let contents = div().size_full().flex().justify_center().items_center().child(picture);
        let surface =
            div().size_full().p(px(16.)).child(contents).on_children_prepainted(move |bounds, _, _| {
                if let Some(child) = bounds.first() {
                    frame.set(child.size);
                }
            });
        if scale <= 1.0 {
            return surface;
        }
        surface
            .cursor(if self.pan.pointer.is_some() { CursorStyle::ClosedHand } else { CursorStyle::OpenHand })
            .on_mouse_down(
                MouseButton::Left,
                cx.listener(|s, e: &MouseDownEvent, w, cx| {
                    s.root.focus(w, cx);
                    s.pan.pointer = Some(e.position);
                    cx.notify()
                }),
            )
            .on_mouse_move(cx.listener(move |s, e: &MouseMoveEvent, _, cx| {
                if !e.dragging() {
                    return;
                }
                if let Some(previous) = s.pan.pointer {
                    s.pan.pointer = Some(e.position);
                    s.pan.offset =
                        limit_offset(s.pan.frame.get(), ratio, scale, s.pan.offset + (e.position - previous));
                    cx.notify();
                }
            }))
            .on_mouse_up(MouseButton::Left, cx.listener(Self::release_drag))
            .on_mouse_up_out(MouseButton::Left, cx.listener(Self::release_drag))
    }
    fn release_drag(&mut self, _: &MouseUpEvent, _: &mut Window, cx: &mut Context<Self>) {
        if self.pan.pointer.take().is_some() {
            cx.notify();
        }
    }
    pub(super) fn zoom_step(&mut self, amount: f32, cx: &mut Context<Self>) {
        if amount == 0. {
            self.book.view_mut().zoom = 1.;
        } else {
            self.book.zoom(amount);
        }
        if self.book.view().zoom <= 1. {
            self.pan = Pan::default();
        }
        self.save_view();
        cx.notify();
    }
}
