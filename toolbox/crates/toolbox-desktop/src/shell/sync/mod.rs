mod persist;
mod projects;
mod runs;
use super::*;
use toolbox_core::api::Page;
use toolbox_core::run::ActiveRun;

#[derive(Default)]
pub(super) struct Sync {
    pub total: usize,
    pub next_page: usize,
    pub waiting_first: bool,
    pub writer: Option<async_channel::Sender<persist::Save>>,
    pub watching: HashSet<String>,
    pub reload: HashSet<String>,
}

pub(super) enum Change {
    Listed(Page<Project>),
    Project(String, api::Result<Box<Project>>),
    Active(Vec<ActiveRun>),
    Snapshot(Box<Run>),
    StreamEnded(String),
    Reconciled(Pending, Option<Box<Run>>),
}

impl Desk {
    pub(super) fn boot(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        self.start_writer();
        let id = self.book.selected.clone();
        if id.is_empty() {
            self.new_draft(w, cx);
            self.sync.waiting_first = true;
        } else {
            self.select(&id, w, cx);
        }
        if !self.local_only() {
            self.synchronize();
            self.load_notices();
        } else if self.api.as_ref().is_some_and(|a| a.blocked()) {
            self.check_update(true);
        }
    }

    pub(super) fn synchronize(&mut self) {
        if self.account.is_none() {
            return;
        }
        let api = self.api.clone().unwrap();
        if api.blocked() {
            self.check_update(true);
            return;
        }
        if self.local_only() {
            self.start("restore", async move { Ok(Msg::Session(api.restore().await?)) });
            return;
        }
        self.refresh_quota();
        self.list(1);
        self.start("active", async move {
            let runs = match api.active_runs().await {
                Ok(items) => items,
                Err(e) if e.missing() => vec![],
                Err(e) => return Err(e),
            };
            Ok(Msg::Sync(Change::Active(runs)))
        });
        let mut ids = Vec::new();
        for r in self.book.runs.all().filter(|r| r.status.active()) {
            ids.push((r.project_id.clone(), r.id.clone()));
        }
        for (p, r) in ids {
            self.subscribe(&p, &r);
            self.poll_run(&p, &r);
        }
        for pending in self.book.pending.clone() {
            self.reconcile(pending);
        }
        let id = self.book.selected.clone();
        if self.book.projects.contains_key(&id) {
            self.load_project(&id)
        }
    }

    pub(super) fn synced(&mut self, update: Change, w: &mut Window, cx: &mut Context<Self>) {
        match update {
            Change::Listed(page) => self.listed(page, w, cx),
            Change::Project(id, result) => {
                match result {
                    Ok(p) => {
                        self.project_errors.remove(&id);
                        self.receive_project(*p);
                    }
                    Err(e) if e.gate() => self.handle_gate(e, w, cx),
                    Err(e) => {
                        self.project_errors.insert(id.clone(), e.to_string());
                    }
                }
                if self.sync.reload.remove(&id) {
                    self.load_project(&id)
                }
            }
            Change::Active(items) => {
                for item in items {
                    self.subscribe(&item.project_id, &item.run_id);
                }
            }
            Change::Snapshot(run) => self.observe_run(*run, false),
            Change::StreamEnded(id) => {
                self.sync.watching.remove(&id);
            }
            Change::Reconciled(pending, run) => {
                if let Some(run) = run {
                    self.accept_run(pending, *run, w, cx)
                } else {
                    self.project_errors.insert(
                        pending.draft_id.clone().unwrap_or(pending.project_id.clone()),
                        "尚未找到这次任务，可以稍后同步或重试原任务。".into(),
                    );
                }
            }
        }
    }
    pub(super) fn handle_gate(&mut self, e: ApiError, w: &mut Window, cx: &mut Context<Self>) {
        if matches!(e, ApiError::Expired) {
            self.signed_out(w, cx);
        } else if matches!(e, ApiError::Upgrade) {
            if !self.panels.required {
                self.check_update(true);
            }
            return;
        }
        self.feedback(e.to_string(), true);
    }
}
