use super::*;

pub(super) struct Event {
    pub(super) epoch: u64,
    pub(super) tag: String,
    pub(super) result: api::Result<Msg>,
}

pub(super) enum Msg {
    Session(Option<Profile>),
    Loaded(Box<Workspace>, HashSet<String>),
    Quota(Quota),
    Sms(u64),
    Reset,
    Saved,
    Image(media::Key, api::Result<Arc<RenderImage>>),
    Sync(sync::Change),
    Work(workflow::Change),
    Panel(panels::Change),
}

impl Desk {
    pub(super) fn start(
        &mut self,
        tag: impl Into<String>,
        job: impl Future<Output = api::Result<Msg>> + Send + 'static,
    ) {
        let tag = tag.into();
        if !tag.is_empty() && !self.busy.insert(tag.clone()) {
            return;
        }
        let tx = self.tx.clone();
        let epoch = self.epoch;
        self.rt.spawn(async move {
            let result = job.await;
            let _ = tx.send(Event { epoch, tag, result }).await;
        });
    }
    pub(super) fn handle(&mut self, event: Event, w: &mut Window, cx: &mut Context<Self>) {
        if self.epoch != event.epoch {
            return;
        }
        self.busy.remove(&event.tag);
        match event.result {
            Ok(msg) => self.accept(msg, w, cx),
            Err(e) if e.gate() => self.handle_gate(e, w, cx),
            Err(e) => self.feedback(e.to_string(), true),
        }
    }

    fn accept(&mut self, msg: Msg, w: &mut Window, cx: &mut Context<Self>) {
        match msg {
            Msg::Session(Some(user)) => self.signed_in(user),
            Msg::Session(None) => {}
            Msg::Sms(seconds) => {
                self.cooldown = Some(Instant::now() + Duration::from_secs(seconds.min(600)));
                self.feedback("验证码已发送", false);
                cx.spawn(async move |this, cx| {
                    for _ in 0..seconds.min(600) {
                        cx.background_executor().timer(Duration::from_secs(1)).await;
                        if this.update(cx, |_, cx| cx.notify()).is_err() {
                            break;
                        }
                    }
                })
                .detach();
            }
            Msg::Reset => {
                self.auth_mode = AuthMode::Login;
                self.form.clear();
                self.feedback("密码已重置，请重新登录", false);
            }
            Msg::Loaded(state, cached) => {
                self.book = Book::restore(*state);
                self.book.cached = cached;
                self.route(Screen::Studio, w, cx);
                self.boot(w, cx);
            }
            Msg::Quota(q) => self.quota = Some(q),
            Msg::Saved => {}
            Msg::Image(key, image) => self.image_ready(key, image, w, cx),
            Msg::Sync(update) => self.synced(update, w, cx),
            Msg::Work(update) => self.work_done(update, w, cx),
            Msg::Panel(update) => self.panel_done(update, w, cx),
        }
    }

    fn signed_in(&mut self, user: Profile) {
        let storage = self.storage.as_ref().unwrap().clone();
        let Ok(account) = storage.account(&user.id) else {
            self.feedback("无法加载账号资料", true);
            return;
        };
        self.profile = Some(user);
        self.account = Some(account.clone());
        self.form.clear();
        self.start("load", async move {
            let msg = tokio::task::spawn_blocking(move || {
                let cached =
                    storage.cache.valid_assets(&account.user)?.into_iter().map(|a| a.asset_id).collect();
                Ok::<_, ApiError>(Msg::Loaded(Box::new(account.read()?), cached))
            })
            .await??;
            Ok(msg)
        });
    }

    pub(super) fn refresh_quota(&mut self) {
        let api = self.api.as_ref().unwrap().clone();
        self.start("quota", async move { Ok(Msg::Quota(api.quota().await?)) });
    }

    pub(super) fn signed_out(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        if let Some(api) = self.api.take() {
            api.stop();
        }
        self.epoch += 1;
        self.busy.clear();
        self.images.clear(w, cx);
        self.sync = sync::Sync::default();
        self.modal = None;
        self.delivery = None;
        self.panels = Panels::default();
        self.project_errors.clear();
        self.book = Book::default();
        self.profile = None;
        self.account = None;
        self.quota = None;
        self.search.clear();
        self.auth_mode = AuthMode::Login;
        self.route(Screen::Auth, w, cx);
        self.connect(false);
    }
}
