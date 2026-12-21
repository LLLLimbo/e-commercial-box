use super::{Desk, Field};
use gpui_kit::{AnyWindowHandle, AppContext, Entity, TestAppContext, px, size};
use gpui_kit::{base::Root, test::TestWindowExt};
use std::sync::Arc;
use toolbox_core::error::ToolboxError;

fn surface(cx: &mut TestAppContext, width: f32, height: f32) -> (AnyWindowHandle, Entity<Desk>) {
    cx.update(gpui_kit::init);
    let runtime =
        Arc::new(tokio::runtime::Builder::new_multi_thread().worker_threads(1).enable_all().build().unwrap());
    let mut desk = None;
    let window = cx.open_window(size(px(width), px(height)), |w, cx| {
        let offline = Err(ToolboxError::Io("isolated".into()));
        let entity = cx.new(|cx| Desk::new(offline, runtime, w, cx));
        desk = Some(entity.clone());
        Root::new(entity, w, cx)
    });
    (window.into(), desk.unwrap())
}

#[gpui_kit::test]
fn sign_in_controls_switch_without_preserving_password(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        w.render_frame(cx);
        assert!(w.find("login").visible());
        w.click("field-Password", cx);
        w.input("temporary", cx);
        w.click("register", cx);
        assert!(w.find("sms").visible());
        assert!(desktop.read(cx).value(Field::Password, cx).is_empty());
        w.click("back", cx);
        assert!(w.try_find("sms").is_none());
        w.click("forgot", cx);
        assert!(w.find("sms").visible());
    })
    .unwrap();
}

#[gpui_kit::test]
fn compact_create_preserves_editing_and_has_reachable_submit(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |desk, cx| desk.new_draft(w, cx));
        w.render_frame(cx);
        let submit = w.find("submit");
        assert!(submit.visible() && submit.bounds().bottom() <= px(760.));
        w.click("field-Title", cx);
        assert_eq!(w.find("field-Title").focused(), Some(true));
        w.input("耳机 Наушники", cx);
        assert_eq!(w.find("field-Title").value(), Some("耳机 Наушники"));
        w.press("left", cx);
        w.press("space", cx);
        assert!(!desktop.read(cx).focus_mode);
    })
    .unwrap();
    cx.run_until_parked();
    cx.update_window(handle, |_, w, cx| {
        let title = desktop.read(cx).book.draft().unwrap().product.title.clone();
        assert!(title.starts_with("耳机 Наушник"), "{title}");
        let first = desktop.read(cx).book.selected.clone();
        w.click("new", cx);
        assert_ne!(desktop.read(cx).book.selected, first);
        assert_eq!(desktop.read(cx).book.drafts[&first].product.title, title);
    })
    .unwrap();
}

#[test]
fn dragged_image_stays_inside_the_viewport_at_any_zoom() {
    use super::pan::limit_offset;
    use gpui_kit::point;
    let frame = size(px(800.), px(600.));
    let max = point(px(1200.), px(-800.));
    // 3:4 image fitted in a landscape canvas is 450 × 600 before zoom.
    assert_eq!(limit_offset(frame, 0.75, 2., max), point(px(50.), px(-300.)));
    assert_eq!(limit_offset(frame, 0.75, 1., max), point(px(0.), px(0.)));
    assert_eq!(limit_offset(frame, 2., 1.25, max), point(px(100.), px(0.)));
}
