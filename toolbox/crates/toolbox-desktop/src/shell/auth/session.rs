use super::*;

impl Desk {
    pub(in crate::shell) fn local_only(&self) -> bool {
        self.account.is_some() && (self.profile.is_none() || self.api.as_ref().is_some_and(|a| a.blocked()))
    }

    pub(in crate::shell) fn session(&mut self, state: api::Resume, cx: &mut Context<Self>) {
        let (id, profile) = match state {
            api::Resume::SignedOut => return,
            api::Resume::Online(user) => {
                self.sso_gen += 1;
                self.sso_url = None;
                cx.activate(true);
                (user.id.clone(), Some(user))
            }
            api::Resume::Local(id) => (id, None),
        };
        if let Some(account) = &self.account {
            if account.user != id {
                return;
            }
            if let Some(profile) = profile {
                self.profile = Some(profile);
                self.images.retry();
                self.notice.clear();
                self.synchronize();
                self.load_notices();
                match self.screen {
                    Screen::Wallet => self.load_ledger(1),
                    Screen::Support => self.load_support(),
                    _ => {}
                }
            } else if self.api.as_ref().is_some_and(|a| a.blocked()) {
                self.check_update(true);
            } else {
                self.feedback("仍无法连接，已保留本机草稿和缓存。", true);
            }
            return;
        }
        let storage = self.storage.as_ref().unwrap().clone();
        let Ok(account) = storage.account(&id) else {
            self.feedback("无法加载账号资料", true);
            return;
        };
        self.profile = profile;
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

    pub(in crate::shell) fn refresh_quota(&mut self) {
        let api = self.api.as_ref().unwrap().clone();
        self.start("quota", async move { Ok(Msg::Quota(api.quota().await?)) });
    }

    pub(in crate::shell) fn signed_out(&mut self, w: &mut Window, cx: &mut Context<Self>) {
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
        self.sso_gen += 1;
        self.sso_url = None;
        self.password_banner_dismissed = false;
        self.route(Screen::Auth, w, cx);
        self.connect(false);
    }
}
