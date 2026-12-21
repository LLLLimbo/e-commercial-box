use super::*;

impl Desk {
    pub(super) fn poll_run(&mut self, project: &str, id: &str) {
        let api = self.api.clone().unwrap();
        let (p, r) = (project.to_owned(), id.to_owned());
        self.start(format!("poll-{id}"), async move {
            Ok(Msg::Sync(Change::Snapshot(Box::new(api.run(&p, &r).await?))))
        });
    }

    pub(super) fn subscribe(&mut self, project: &str, id: &str) {
        if !self.sync.watching.insert(id.into()) {
            return;
        }
        let (p, r) = (project.to_owned(), id.to_owned());
        let api = self.api.clone().unwrap();
        let epoch = self.epoch;
        let out = self.tx.clone();
        self.start(format!("stream-{id}"), async move {
            let (tx, mut rx) = tokio::sync::mpsc::channel(4);
            let stream = api.watch_run(&p, &r, tx);
            let relay = async {
                while let Some(run) = rx.recv().await {
                    let msg = Msg::Sync(Change::Snapshot(Box::new(run)));
                    if out.send(Event { epoch, tag: String::new(), result: Ok(msg) }).await.is_err() {
                        break;
                    }
                }
            };
            let (result, _) = tokio::join!(stream, relay);
            if let Err(e) = result
                && e.gate()
            {
                return Err(e);
            }
            Ok(Msg::Sync(Change::StreamEnded(r)))
        });
    }

    pub(in crate::shell) fn observe_run(&mut self, run: Run, resumed: bool) {
        let p = run.project_id.clone();
        let changed =
            if resumed { self.book.runs.resume(run.clone()) } else { self.book.runs.apply(run.clone()) };
        if !changed {
            return;
        }
        self.save(run.clone());
        if run.status.active() {
            self.subscribe(&p, &run.id);
        }
        if run.status.waiting() || !run.status.active() {
            self.refresh_quota();
            if self.screen == Screen::Wallet {
                self.load_ledger(1);
            }
        }
        if self.book.update_copy(&run) {
            let view = self.book.ensure_view(&p).clone();
            self.save(view);
            if p == self.book.selected && self.screen == Screen::Studio {
                self.form.clear();
            }
        }
        if !self.book.projects.contains_key(&p) {
            self.book.front(&p);
        }
        self.load_project(&p);
    }

    pub(in crate::shell) fn reconcile(&mut self, pending: Pending) {
        let api = self.api.clone().unwrap();
        self.start(format!("lookup-{}", pending.key), async move {
            let item = api.lookup(&pending.key).await?.map(Box::new);
            Ok(Msg::Sync(Change::Reconciled(pending, item)))
        });
    }
}
