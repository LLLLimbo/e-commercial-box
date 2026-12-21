use super::*;

pub(in crate::shell) enum Save {
    Accepted(Pending, Box<Run>),
    Barrier(tokio::sync::oneshot::Sender<()>),
    Draft(Box<Draft>),
    View(ViewState),
    Run(Box<Run>),
    Project(Box<Project>),
    Select(String),
    ForgetDraft(String),
    ForgetProject(String),
    Read(String),
}
impl From<Draft> for Save {
    fn from(v: Draft) -> Self {
        Self::Draft(Box::new(v))
    }
}
impl From<ViewState> for Save {
    fn from(v: ViewState) -> Self {
        Self::View(v)
    }
}
impl From<Run> for Save {
    fn from(v: Run) -> Self {
        Self::Run(Box::new(v))
    }
}
impl From<Project> for Save {
    fn from(v: Project) -> Self {
        Self::Project(Box::new(v))
    }
}

impl Save {
    fn write(self, account: &Account, storage: &Storage) -> toolbox_core::error::Result<()> {
        match self {
            Self::Accepted(pending, run) => account.accept(&pending, &run),
            Self::Barrier(tx) => {
                let _ = tx.send(());
                Ok(())
            }
            Self::Draft(d) => account.save(d.as_ref()),
            Self::View(v) => account.save(&v),
            Self::Project(p) => account.save(p.as_ref()),
            Self::Run(r) => account.save(r.as_ref()),
            Self::Select(id) => account.select(&id),
            Self::ForgetDraft(id) => {
                account.remove::<Draft>(&id)?;
                account.remove::<ViewState>(&id)
            }
            Self::ForgetProject(id) => account.delete_project(&id),
            Self::Read(id) => {
                storage.db.mark_announcement_read(&account.user, &id, chrono::Utc::now().timestamp())?;
                Ok(())
            }
        }
    }
}

impl Desk {
    pub(super) fn start_writer(&mut self) {
        let (tx, rx) = async_channel::bounded::<Save>(256);
        let account = self.account.clone().unwrap();
        let storage = self.storage.clone().unwrap();
        let epoch = self.epoch;
        let out = self.tx.clone();
        self.sync.writer = Some(tx);
        self.rt.spawn_blocking(move || {
            while let Ok(job) = rx.recv_blocking() {
                if let Err(e) = job.write(&account, &storage) {
                    let _ = out.send_blocking(Event { epoch, tag: String::new(), result: Err(e.into()) });
                }
            }
        });
    }
    pub(in crate::shell) fn flush_drafts(&mut self) -> tokio::sync::oneshot::Receiver<()> {
        let (tx, rx) = tokio::sync::oneshot::channel();
        self.save(Save::Barrier(tx));
        rx
    }

    pub(in crate::shell) fn record_acceptance(&mut self, pending: Pending, run: Run) {
        self.save(Save::Accepted(pending, Box::new(run)));
    }

    pub(in crate::shell) fn save(&mut self, item: impl Into<Save>) {
        if let Some(tx) = &self.sync.writer
            && tx.try_send(item.into()).is_err()
        {
            self.feedback("本机保存队列已满，请稍后再试。", true);
        }
    }
    pub(in crate::shell) fn save_selection(&mut self) {
        self.save(Save::Select(self.book.selected.clone()));
    }
    pub(in crate::shell) fn save_view(&mut self) {
        self.save(self.book.view().clone());
    }
    pub(in crate::shell) fn save_draft(&mut self) {
        if let Some(d) = self.book.draft().cloned() {
            self.save(d)
        }
    }
    pub(in crate::shell) fn forget(&mut self, id: &str, cloud: bool) {
        self.save(if cloud { Save::ForgetProject(id.into()) } else { Save::ForgetDraft(id.into()) });
        self.book.remove(id);
    }
    pub(in crate::shell) fn mark_read(&mut self, id: &str) {
        self.save(Save::Read(id.into()));
    }
}
