use super::{Desk, Field};
use gpui_kit::{AnyWindowHandle, AppContext, Entity, TestAppContext, px, size};
use gpui_kit::{base::Root, test::TestWindowExt};
use std::sync::Arc;
use toolbox_core::error::ToolboxError;

#[test]
fn icons_are_embedded_even_when_run_away_from_the_build_machine() {
    use gpui_kit::{
        AssetSource,
        assets::{AllAssets, IconName},
    };
    for icon in [IconName::PawPrint, IconName::ChevronRight, IconName::Settings] {
        let data = AllAssets.load(&icon.path()).unwrap().unwrap();
        assert!(matches!(data, std::borrow::Cow::Borrowed(_)), "{icon:?}");
    }
}

fn surface(cx: &mut TestAppContext, width: f32, height: f32) -> (AnyWindowHandle, Entity<Desk>) {
    cx.update(gpui_kit::init);
    cx.update(super::commands::init);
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
fn sso_auth_has_no_sms_or_password_inputs_and_supports_cancel(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        w.render_frame(cx);
        assert!(w.find("sso-login").visible());
        assert!(w.find("sso-register").visible());
        for absent in ["field-Phone", "field-Sms", "field-Password", "sms", "register", "forgot"] {
            assert!(w.try_find(absent).is_none(), "legacy control {absent} should be removed");
        }
        desktop.update(cx, |s, cx| {
            s.sso_url = Some("https://example.logto.app/oidc/auth".into());
            cx.notify();
        });
        w.render_frame(cx);
        assert!(w.find("reopen-browser").visible());
        assert!(w.find("cancel-sso").visible());
        w.click("cancel-sso", cx);
        w.render_frame(cx);
        assert!(w.find("sso-login").visible());
        assert!(w.try_find("reopen-browser").is_none());
        // Stale cancellation event from an older SSO generation must not wipe a newer flow.
        desktop.update(cx, |s, cx| {
            s.sso_gen = 2;
            s.sso_url = Some("https://example.logto.app/oidc/auth?next=2".into());
            s.busy.insert("sso:2".into());
            s.handle(
                super::Event {
                    epoch: s.epoch,
                    tag: "sso:1".into(),
                    result: Err(toolbox_core::api::ApiError::Input("已取消登录".into())),
                },
                w,
                cx,
            );
            assert!(s.sso_url.is_some());
            assert!(s.busy.contains("sso:2"));
            assert!(s.notice.is_empty());
        });
    })
    .unwrap();
}

#[gpui_kit::test]
fn password_banner_and_mode_follow_has_password(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    let profile = |has_password: bool| toolbox_core::api::Profile {
        id: "u1".into(),
        phone: "13800001111".into(),
        available_quota: 10,
        frozen_quota: 0,
        total_generated: 0,
        has_password,
        auth_provider: "logto".into(),
    };
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| {
            s.profile = Some(profile(false));
            s.new_draft(w, cx);
        });
        w.render_frame(cx);
        assert!(w.find("setup-password-cta").visible());
        assert!(w.find("dismiss-password-banner").visible());
        w.click("setup-password-cta", cx);
        w.render_frame(cx);
        assert!(w.find("set-password").visible());
        assert!(w.try_find("field-Password").is_none());
        assert!(w.try_find("change-password").is_none());
        desktop.update(cx, |s, cx| s.route(super::Screen::Studio, w, cx));
        w.render_frame(cx);
        assert!(w.find("setup-password-cta").visible());
        w.click("dismiss-password-banner", cx);
        w.render_frame(cx);
        assert!(w.try_find("setup-password-cta").is_none());
        desktop.update(cx, |s, cx| {
            s.profile = Some(profile(true));
            s.route(super::Screen::Studio, w, cx);
        });
        w.render_frame(cx);
        assert!(w.try_find("setup-password-cta").is_none());
        desktop.update(cx, |s, cx| s.route(super::Screen::Password, w, cx));
        w.render_frame(cx);
        assert!(w.find("change-password").visible());
        assert!(w.find("field-Password").visible());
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

#[gpui_kit::test]
fn filmstrip_follows_keyboard_and_exports_only_active_versions(cx: &mut TestAppContext) {
    use chrono::{Duration, Utc};
    use serde_json::json;
    let (handle, desktop) = surface(cx, 1200., 760.);
    let sections:Vec<_>=(0..30).map(|i| json!({
        "id": format!("s{i}"), "orderIndex":i, "kind":if i<10{"HERO"}else{"DETAIL"},
        "versions":[{"id":format!("old{i}"),"versionNumber":1},{"id":format!("live{i}"),"versionNumber":2}],
        "currentAssetId":format!("live{i}")
    })).collect();
    let project = serde_json::from_value(json!({
        "id":"p", "name":"测试商品", "heroCount":10, "detailCount":20,
        "expiresAt":Utc::now()+Duration::days(5), "sections":sections
    }))
    .unwrap();
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |d, cx| {
            d.book.receive(project);
            d.book.select("p");
            d.route(super::Screen::Studio, w, cx);
        });
        w.render_frame(cx);
        w.simulate_next_frame(cx);
        w.press("left", cx);
        w.render_frame(cx);
        assert_eq!(desktop.read(cx).book.selected_index(), 29);
        assert!(desktop.read(cx).film_scroll.offset().x < px(0.));
        assert!(w.simulate_next_frame(cx) > 0, "refresh the visible thumbnails after the scroll is applied");
        w.render_frame(cx);
        assert_eq!(w.simulate_next_frame(cx), 0, "resting filmstrip should stay idle");
        w.press("right", cx);
        w.render_frame(cx);
        assert_eq!(desktop.read(cx).book.selected_index(), 0);
        assert_eq!(desktop.read(cx).film_scroll.offset().x, px(0.));
        desktop.update(cx, |d, _| d.book.preview = Some("old0".into()));
        w.press(shortcut("ctrl-e", "cmd-e"), cx);
        assert!(matches!(desktop.read(cx).modal, Some(super::Dialog::Export)));
        let export = desktop.read(cx).delivery.as_ref().unwrap();
        assert_eq!(export.items.len(), 30);
        assert_eq!(export.items[0].asset_id, "live0");
        assert_eq!(export.versions[0], "01 · V2");
    })
    .unwrap();
}

fn shortcut(pc: &'static str, mac: &'static str) -> &'static str {
    if cfg!(target_os = "macos") { mac } else { pc }
}

#[gpui_kit::test]
fn new_product_is_a_window_command_only_in_an_unobstructed_workspace(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        let new = shortcut("ctrl-n", "cmd-n");
        w.render_frame(cx);
        w.press(new, cx);
        assert!(desktop.read(cx).book.drafts.is_empty());
        desktop.update(cx, |s, cx| s.new_draft(w, cx));
        w.render_frame(cx);
        let first = desktop.read(cx).book.selected.clone();
        w.press(new, cx);
        w.render_frame(cx);
        assert_ne!(desktop.read(cx).book.selected, first);
        desktop.update(cx, |s, cx| {
            s.modal = Some(super::Dialog::Logout);
            cx.notify()
        });
        w.render_frame(cx);
        w.press(new, cx);
        assert_eq!(desktop.read(cx).book.drafts.len(), 2);
        assert!(matches!(desktop.read(cx).modal, Some(super::Dialog::Logout)));
    })
    .unwrap();
}

#[gpui_kit::test]
fn confirmation_keeps_keys_away_from_the_underlying_form(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| s.new_draft(w, cx));
        w.render_frame(cx);
        w.click("field-Title", cx);
        assert!(desktop.read(cx).typing(w, cx));
        desktop.update(cx, |s, cx| {
            s.modal = Some(super::Dialog::Logout);
            cx.notify()
        });
        w.render_frame(cx);
        assert!(!desktop.read(cx).typing(w, cx));
        for key in ["tab", "tab", "tab", "shift-tab"] {
            w.press(key, cx);
            w.render_frame(cx);
            let trap = gpui_kit::base::active_focus_trap(w, cx).expect("modal should own keyboard focus");
            assert!(trap.contains_focused(w, cx));
        }
        w.press("escape", cx);
        w.render_frame(cx);
        assert!(desktop.read(cx).modal.is_none());
        assert!(desktop.read(cx).typing(w, cx));
    })
    .unwrap();
}

#[gpui_kit::test]
fn missing_information_keeps_the_original_in_view_until_results_arrive(cx: &mut TestAppContext) {
    use serde_json::json;
    let (handle, desktop) = surface(cx, 1200., 760.);
    let project = serde_json::from_value(json!({
        "id":"p","name":"商品","heroCount":2,
        "assets":[{"id":"src","kind":"source_main"}],
        "sections":[{"id":"s0","orderIndex":0},{"id":"s1","orderIndex":1}]
    }))
    .unwrap();
    let waiting = serde_json::from_value(json!({
        "id":"r","projectId":"p","runType":"create","status":"WAITING_INPUT","updatedAt":chrono::Utc::now()
    }))
    .unwrap();
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |d, cx| {
            d.book.receive(project);
            d.book.runs.apply(waiting);
            d.book.select("p");
            d.route(super::Screen::Studio, w, cx);
        });
        w.render_frame(cx);
        w.press("right", cx);
        assert_eq!(desktop.read(cx).book.selected_index(), 0);
        assert!(desktop.read(cx).form.contains_key(&Field::Answer));
        assert!(w.find("skip").visible());
    })
    .unwrap();
}

#[gpui_kit::test]
fn urgent_announcement_precedes_regular_modal_and_is_acknowledged_once(cx: &mut TestAppContext) {
    use super::panels::Change;
    let (handle, desktop) = surface(cx, 1200., 760.);
    let items = ["info", "urgent"]
        .map(|level| {
            serde_json::from_value(serde_json::json!({
                "id":level,"displayMode":"modal","title":level,"bodyMd":"内容","level":level
            }))
            .unwrap()
        })
        .to_vec();
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| {
            s.new_draft(w, cx);
            s.panel_done(Change::Notices(items.clone(), Default::default()), w, cx)
        });
        w.render_frame(cx);
        w.press("escape", cx);
        assert!(matches!(&desktop.read(cx).modal,Some(super::Dialog::Notice(a)) if a.id=="urgent"));
        w.click("acknowledge", cx);
        assert!(matches!(&desktop.read(cx).modal,Some(super::Dialog::Notice(a)) if a.id=="info"));
        w.render_frame(cx);
        w.click("acknowledge", cx);
        desktop.update(cx, |s, cx| s.panel_done(Change::Notices(items, Default::default()), w, cx));
        assert!(desktop.read(cx).modal.is_none());
    })
    .unwrap();
}

#[gpui_kit::test]
fn withdrawn_update_cannot_leave_an_old_installer_available(cx: &mut TestAppContext) {
    use super::panels::Change;
    let (handle, desktop) = surface(cx, 1200., 760.);
    let release = serde_json::from_value(serde_json::json!({
        "version":"10.1.0", "url":"https://example.org/installer.exe", "signature":"sample"
    }))
    .unwrap();
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| {
            s.panel_done(Change::Update(Some(release), true), w, cx);
            assert!(s.panels.release.is_some());
            s.panel_done(Change::Update(None, true), w, cx);
            assert!(s.panels.release.is_none());
            assert!(s.modal.is_none());
        });
    })
    .unwrap();
}

#[gpui_kit::test]
fn a_copy_finishing_in_the_background_preserves_the_new_selection_and_text(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| s.new_draft(w, cx));
        w.render_frame(cx);
        w.click("field-Title", cx);
        w.input("正在编辑", cx);
        let original = desktop.read(cx).book.selected.clone();
        desktop.update(cx, |s, cx| {
            let copy = super::Project { id: "copy".into(), name: "副本".into(), ..Default::default() };
            s.work_done(super::workflow::Change::Cloned("older".into(), Box::new(copy)), w, cx);
        });
        w.render_frame(cx);
        assert_eq!(desktop.read(cx).book.selected, original);
        assert_eq!(w.find("field-Title").value(), Some("正在编辑"));
        assert!(desktop.read(cx).book.drafts.values().any(|d| d.project_id.as_deref() == Some("copy")));
    })
    .unwrap();
}

fn draft_with_two_images(
    s: &mut Desk,
    w: &mut gpui_kit::Window,
    cx: &mut gpui_kit::Context<Desk>,
) -> toolbox_core::project::Draft {
    use toolbox_core::project::Source;
    s.new_draft(w, cx);
    let draft = s.book.drafts.get_mut(&s.book.selected).unwrap();
    draft.sources = vec![Source::remote("one"), Source::remote("two")];
    s.source_options = true;
    draft.clone()
}

#[gpui_kit::test]
fn rejected_import_keeps_the_current_image_and_panel(cx: &mut TestAppContext) {
    use super::workflow::Change;
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| {
            let mut draft = draft_with_two_images(s, w, cx);
            for index in [None, Some(1)] {
                s.work_done(Change::Sources(Box::new(draft.clone()), vec!["too large".into()], index), w, cx);
                assert_eq!(s.project_errors[&draft.id], "too large");
                assert_eq!(s.book.view().selected_source, 0);
                assert!(s.source_options);
            }
            draft.sources.push(toolbox_core::project::Source::remote("three"));
            s.work_done(Change::Sources(Box::new(draft), vec!["other file rejected".into()], None), w, cx);
            assert_eq!(s.book.view().selected_source, 2);
            assert!(!s.source_options);
            assert_eq!(s.project_errors[&s.book.selected], "other file rejected");
        });
    })
    .unwrap();
}

#[gpui_kit::test]
fn dismissing_an_alert_returns_arrow_keys_to_the_canvas(cx: &mut TestAppContext) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| {
            draft_with_two_images(s, w, cx);
            s.feedback("test", true);
        });
        w.render_frame(cx);
        w.click("dismiss", cx);
        w.render_frame(cx);
        assert!(w.try_find("dismiss").is_none());
        w.press("right", cx);
        assert_eq!(desktop.read(cx).book.view().selected_source, 1);
    })
    .unwrap();
}

#[gpui_kit::test]
fn managed_installation_preserves_the_local_workspace_without_offering_a_second_installer(
    cx: &mut TestAppContext,
) {
    let (handle, desktop) = surface(cx, 1200., 760.);
    cx.update_window(handle, |_, w, cx| {
        desktop.update(cx, |s, cx| {
            s.new_draft(w, cx);
            s.panels.release=Some(serde_json::from_value(serde_json::json!({
                "version":"2.0.0","isForce":true,"signature":"test","url":"https://example.invalid/test.exe"
            })).unwrap());
            s.panels.required = true;
            s.panels.managed_msi = true;
            s.modal = Some(super::Dialog::Update);
        });
        w.render_frame(cx);
        assert!(w.try_find("install").is_none());
        w.click("postpone", cx);
        assert!(desktop.read(cx).modal.is_none());
        assert!(desktop.read(cx).panels.required);
        assert!(desktop.read(cx).book.draft().is_some());
    })
    .unwrap();
}
