use super::*;

pub(super) struct Event {
    pub(super) epoch: u64,
    pub(super) tag: String,
    pub(super) result: api::Result<Msg>,
}

pub(super) enum Msg {
    Session(api::Resume),
    SsoOpened(u64, String),
    Loaded(Box<Workspace>, HashSet<String>),
    Quota(Quota),
    Saved,
    Image(media::Loaded),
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
        if let Some(gen_str) = event.tag.strip_prefix("sso:") {
            if gen_str.parse::<u64>().ok() != Some(self.sso_gen) {
                return;
            }
            if event.result.is_err() {
                self.sso_url = None;
            }
        }
        match event.result {
            Ok(msg) => self.accept(msg, w, cx),
            Err(e) if e.gate() => self.handle_gate(e, w, cx),
            Err(e) => self.feedback(e.to_string(), true),
        }
    }

    fn accept(&mut self, msg: Msg, w: &mut Window, cx: &mut Context<Self>) {
        match msg {
            Msg::Session(state) => self.session(state, cx),
            Msg::SsoOpened(generation, url) => {
                if generation != self.sso_gen {
                    return;
                }
                let _ = open::that_detached(&url);
                self.sso_url = Some(url);
            }
            Msg::Loaded(state, cached) => {
                self.book = Book::restore(*state);
                self.book.cached = cached;
                self.route(Screen::Studio, w, cx);
                self.boot(w, cx);
            }
            Msg::Quota(q) => self.quota = Some(q),
            Msg::Saved => {}
            Msg::Image(image) => self.image_ready(image, w, cx),
            Msg::Sync(update) => self.synced(update, w, cx),
            Msg::Work(update) => self.work_done(update, w, cx),
            Msg::Panel(update) => self.panel_done(update, w, cx),
        }
    }
}
