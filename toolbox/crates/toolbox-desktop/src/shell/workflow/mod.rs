mod controls;
mod recovery;
mod sources;
mod submit;
pub(super) use submit::Control;
mod fields;
use super::*;

pub(super) enum Change {
    Sources(Box<Draft>, Vec<String>, Option<usize>),
    Analyzed(Box<Draft>, Box<Project>),
    Accepted(Pending, Box<Run>),
    Delayed(Pending, Option<Box<Draft>>),
    Rejected(Pending, ApiError),
    Progress(Box<Run>, bool),
    Activated(String),
    Cloned(Box<Project>),
    SubmitFailed(Box<Draft>, ApiError),
    Failed(String, ApiError),
}

impl Desk {
    pub(super) fn new_draft(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        let d = Draft::default();
        let id = d.id.clone();
        self.book.add_draft(d);
        self.select(&id, w, cx);
    }

    pub(super) fn select(&mut self, id: &str, w: &mut Window, cx: &mut Context<Self>) {
        self.sync.waiting_first = false;
        self.pan = Default::default();
        self.book.select(id);
        self.route(Screen::Studio, w, cx);
        self.film_scroll = ScrollHandle::new();
        self.source_options = false;
        self.expanded = self
            .book
            .draft()
            .is_some_and(|d| d.product.composition.is_some() || !d.product.sale_quantity.is_empty());
        if let Some(d) = self.book.draft() {
            if let Some(p) = d.project_id.clone()
                && !self.book.detail.contains(&p)
            {
                self.load_project(&p);
            }
        } else {
            self.load_project(id);
        }
        self.save_selection();
    }

    pub(super) fn pick(&mut self, i: usize, w: &mut Window, cx: &mut Context<Self>) {
        self.pan = Default::default();
        self.book.pick(i);
        self.form.clear();
        self.save_view();
        self.root.focus(w, cx);
        self.film_scroll.scroll_to_item(i);
        cx.notify()
    }
    pub(super) fn locked_draft(&self, id: &str) -> bool {
        self.busy.contains(&format!("submit-{id}"))
            || self.busy.contains(&format!("import-{id}"))
            || self.book.unresolved(id, None).is_some()
    }
    pub(super) fn status(&self, id: &str) -> String {
        if self.busy.contains(&format!("submit-{id}")) {
            return "正在提交".into();
        }
        if self.book.pending.iter().any(|p| p.project_id == id || p.draft_id.as_deref() == Some(id)) {
            return "待核对".into();
        }
        if self.book.drafts.contains_key(id) {
            return "本机草稿".into();
        }
        if let Some(r) = self.book.runs.latest(id)
            && r.status != Status::Completed
        {
            return r.label();
        }
        if let Some(p) = self.book.projects.get(id) {
            let now = chrono::Utc::now();
            if !p.writable(now) {
                return if self.book.hits(p) > 0 { "本机只读" } else { "已到期" }.into();
            }
            let hours = (p.expires_at - now).num_hours();
            if hours < 48 {
                return format!("云端剩 {} 小时", hours.max(1));
            }
            let count = p.sections.iter().filter(|s| s.active().is_some()).count();
            if count > 0 {
                return format!("已出图 · {count} 张");
            }
            if self.book.detail.contains(id) {
                return "待生成".into();
            }
        }
        "云端作品".into()
    }

    pub(super) fn work_done(&mut self, update: Change, w: &mut Window, cx: &mut Context<Self>) {
        match update {
            Change::Sources(d, errors, index) => self.sources_done(*d, errors, index, cx),
            Change::Analyzed(d, p) => {
                self.receive_project(*p);
                if d.id == self.book.selected {
                    self.feedback("已识别商品，请核对商品资料。", false);
                }
                self.save(*d.clone());
                self.book.drafts.insert(d.id.clone(), *d);
                self.refresh_quota();
            }
            Change::Accepted(pending, run) => self.accept_run(pending, *run, w, cx),
            Change::Rejected(pending, e) => {
                self.book.pending.retain(|p| p.key != pending.key);
                let id = pending.draft_id.unwrap_or(pending.project_id);
                self.work_done(Change::Failed(id, e), w, cx);
            }
            Change::Delayed(pending, prepared) => {
                if let Some(draft) = prepared {
                    self.book.drafts.insert(draft.id.clone(), *draft);
                }
                if !self.book.pending.iter().any(|p| p.key == pending.key) {
                    self.book.pending.push(pending.clone());
                }

                self.reconcile(pending);
                self.refresh_quota();
            }
            Change::Progress(run, resumed) => self.observe_run(*run, resumed),
            Change::Activated(id) => {
                if self.book.selected == id {
                    self.book.preview = None;
                    self.book.layout = Mode::Single;
                }
                self.load_project(&id);
            }
            Change::Cloned(p) => {
                let draft = p.as_draft();
                let id = draft.id.clone();
                self.receive_project(*p);
                self.book.add_draft(draft);
                self.select(&id, w, cx);
                self.save_draft();
            }
            Change::SubmitFailed(draft, e) => {
                let id = draft.id.clone();
                self.book.drafts.insert(id.clone(), *draft);
                self.work_done(Change::Failed(id, e), w, cx);
            }
            Change::Failed(id, e) => {
                if e.gate() {
                    self.handle_gate(e, w, cx)
                } else {
                    self.project_errors.insert(id, e.to_string());
                    self.refresh_quota();
                }
            }
        }
    }
}
