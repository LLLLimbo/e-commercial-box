mod auth;
pub(crate) mod commands;
mod dialogs;
mod events;
mod form;
mod library;
mod media;
mod motion;
mod navigation;
mod pan;
mod panels;
mod studio;
mod style;
mod sync;
#[cfg(test)]
mod tests;
mod workflow;

use crate::book::{Book, Filter, Layout as Mode};
use dialogs::Dialog;
use events::{Event, Msg};
use form::{Field, Form};
use gpui_kit::{assets::IconName as Icon, prelude::*, *};
use media::{Images, Photo};
use panels::Panels;
use std::{
    collections::{HashMap, HashSet},
    path::PathBuf,
    sync::Arc,
    time::{Duration, Instant},
};
use style::*;
use tokio::runtime::Runtime;
use toolbox_core::delivery::Delivery;
use toolbox_core::local::{Pending, ViewState};
use toolbox_core::run::{CopyPage, EditMode, Status};
use toolbox_core::{
    api::{self, Api, ApiError, Profile, Quota},
    local::{Account, Storage, Workspace},
    project::{Draft, Project},
    run::Run,
};

#[derive(Default, Debug, Clone, Copy, PartialEq, Eq)]
enum Screen {
    #[default]
    Auth,
    Studio,
    Library,
    Wallet,
    Settings,
    Support,
    Inbox,
    Password,
}

#[derive(Default, Clone, Copy, PartialEq, Eq)]
enum AuthMode {
    #[default]
    Login,
    Register,
    Reset,
}

pub struct Desk {
    c: Colors,
    theme: String,
    reduced: bool,
    root: FocusHandle,
    dialog_focus: dialogs::DialogFocus,
    rt: Arc<Runtime>,
    storage: Option<Storage>,
    api: Option<Arc<Api>>,
    tx: async_channel::Sender<Event>,
    epoch: u64,
    busy: HashSet<String>,
    profile: Option<Profile>,
    account: Option<Account>,
    quota: Option<Quota>,
    screen: Screen,
    auth_mode: AuthMode,
    cooldown: Option<Instant>,
    book: Book,
    form: Form,
    notice: String,
    problem: bool,
    filter: Filter,
    search: String,
    compact: bool,
    focus_mode: bool,
    pan: pan::Pan,
    images: Images,
    panels: Panels,
    modal: Option<Dialog>,
    delivery: Option<Delivery>,
    sync: sync::Sync,
    project_errors: HashMap<String, String>,
    library_scroll: ScrollHandle,
    film_scroll: ScrollHandle,
    expanded: bool,
    source_options: bool,
    library_page: usize,
}

impl Desk {
    pub fn new(
        storage: toolbox_core::error::Result<Storage>,
        rt: Arc<Runtime>,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Self {
        let (tx, rx) = async_channel::bounded::<Event>(64);
        let storage = storage.ok();
        let get =
            |key| storage.as_ref().and_then(|s| s.db.get_setting(key, None).ok().flatten()).map(|s| s.value);
        let theme = get("theme").unwrap_or_else(|| "light".into());
        let reduced = get("reduce_motion").as_deref() == Some("true");
        motion::apply(reduced, cx);
        let c = Colors::theme(&theme, w, cx);
        let root = cx.focus_handle();
        root.focus(w, cx);
        cx.observe_window_appearance(w, |this, w, cx| {
            if this.theme == "system" {
                this.c = Colors::theme("system", w, cx);
                cx.notify();
            }
        })
        .detach();
        let mut app = Self {
            c,
            theme,
            reduced,
            root,
            dialog_focus: dialogs::DialogFocus::new(cx),
            rt,
            storage,
            api: None,
            tx,
            epoch: 0,
            busy: HashSet::new(),
            profile: None,
            account: None,
            quota: None,
            screen: Screen::Auth,
            auth_mode: AuthMode::Login,
            cooldown: None,
            book: Book::default(),
            form: Form::new(),
            notice: String::new(),
            problem: false,
            filter: Filter::All,
            search: String::new(),
            compact: false,
            focus_mode: false,
            pan: pan::Pan::default(),
            images: Images::default(),
            panels: Panels::default(),
            modal: None,
            delivery: None,
            sync: sync::Sync::default(),
            project_errors: HashMap::new(),
            library_scroll: ScrollHandle::new(),
            film_scroll: ScrollHandle::new(),
            expanded: false,
            source_options: false,
            library_page: 0,
        };
        cx.spawn_in(w, async move |this, cx| {
            while let Ok(event) = rx.recv().await {
                if this
                    .update_in(cx, |desk, w, cx| {
                        desk.handle(event, w, cx);
                        while let Ok(event) = rx.try_recv() {
                            desk.handle(event, w, cx);
                        }
                        cx.notify();
                    })
                    .is_err()
                {
                    break;
                }
            }
        })
        .detach();
        app.connect(true);
        app.check_update(false);
        cx.spawn(async move |this, cx| {
            loop {
                cx.background_executor().timer(Duration::from_secs(4 * 60 * 60)).await;
                if this.update(cx, |s, _| s.check_update(false)).is_err() {
                    break;
                }
            }
        })
        .detach();
        cx.observe_window_activation(w, |this, w, cx| {
            gpui_kit::base::apply_system_reduce_motion(cx);
            if w.is_window_active()
                && this.account.is_some()
                && !this.api.as_ref().is_some_and(|a| a.blocked())
            {
                this.synchronize();
            }
        })
        .detach();
        app
    }

    fn connect(&mut self, restore: bool) {
        let Some(storage) = &self.storage else {
            self.feedback("无法打开本机数据库，请检查目录权限和可用空间后重启。", true);
            return;
        };
        let origin = api::ORIGIN.to_owned();
        #[cfg(debug_assertions)]
        let origin = std::env::var("TOOLBOX_DEV_ORIGIN").unwrap_or(origin);
        match Api::new(&origin, api::platform(), storage.auth.clone()) {
            Err(e) => self.feedback(e.to_string(), true),
            Ok(api) => {
                let api = Arc::new(api);
                self.api = Some(api.clone());
                if restore {
                    self.start("restore", async move { Ok(Msg::Session(api.restore().await?)) });
                }
            }
        }
    }

    fn feedback(&mut self, message: impl Into<String>, problem: bool) {
        self.notice = message.into();
        self.problem = problem;
    }
    fn route(&mut self, screen: Screen, w: &mut Window, cx: &mut Context<Self>) {
        self.screen = screen;
        self.form.clear();
        self.notice.clear();
        self.focus_mode = false;
        self.root.focus(w, cx);
        cx.notify();
    }
}

impl Render for Desk {
    fn render(&mut self, w: &mut Window, cx: &mut Context<Self>) -> impl IntoElement {
        let c = self.c;
        self.dialog_focus.sync(self.modal.is_some(), &self.root, w, cx);
        let body = if self.screen == Screen::Auth { self.auth_view(w, cx) } else { self.workspace(w, cx) };
        let mut view = col()
            .track_focus(&self.root)
            .size_full()
            .overflow_hidden()
            .bg(c.bg)
            .text_color(c.text)
            .font_family(FONT)
            .text_size(px(13.))
            .line_height(px(20.))
            .child(body)
            .on_key_down(cx.listener(Self::hotkey))
            .on_drop(
                cx.listener(|s, paths: &ExternalPaths, _, cx| s.import(paths.paths().to_vec(), None, cx)),
            );
        if self.modal.is_some() {
            view = view.child(self.dialog(cx));
        }
        self.with_commands(view, w, cx)
    }
}

impl Drop for Desk {
    fn drop(&mut self) {
        if let Some(api) = &self.api {
            api.stop();
        }
        self.tx.close();
        self.sync.writer.take();
    }
}
