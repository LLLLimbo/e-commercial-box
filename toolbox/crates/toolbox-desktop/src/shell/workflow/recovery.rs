use super::*;
impl Desk {
    pub(in crate::shell) fn pending_panel(&self, intent: &Pending, cx: &Context<Self>) -> Div {
        let c = self.c;
        let checking = self.busy.contains(&format!("lookup-{}", intent.key));
        let retry = intent.clone();
        let label = if checking { "核对任务中…" } else { "核对并重试原任务" };
        let mut body = col()
            .gap(px(12.))
            .child(c.title("任务待核对"))
            .child(c.hint("上次提交时连接中断。先查询任务，已受理的任务会直接恢复。"));
        if let Some((mode, note)) = &intent.edit {
            body = body.child(text(mode.label(), 14., c.text)).child(c.hint(note.clone()));
        }
        let sync = intent.clone();
        body.child(self.button(
            "lookup",
            "仅同步状态",
            if checking { Tone::Off } else { Tone::Secondary },
            cx,
            move |s, _, cx| {
                s.reconcile(sync.clone());
                s.refresh_quota();
                cx.notify()
            },
        ))
        .child(self.button(
            "retry-original",
            label,
            if checking { Tone::Off } else { Tone::Selected },
            cx,
            move |s, _, cx| s.retry_original(retry.clone(), cx),
        ))
    }
}

pub(super) async fn submit_run(
    api: &Api,
    account: &Account,
    pending: Pending,
    retry: bool,
) -> api::Result<Change> {
    if retry && let Some(run) = api.lookup(&pending.key).await? {
        return Ok(Change::Accepted(pending, Box::new(run)));
    }
    account.save(&pending)?;
    let result = match (&pending.section_id, &pending.edit) {
        (Some(id), Some((mode, note))) => api.refine(id, *mode, note, &pending.key).await,
        (None, None) => api.start_run(&pending.project_id, &pending.key).await,
        _ => return Err(ApiError::InvalidData),
    };
    match result {
        Ok(run) => {
            if run.project_id != pending.project_id || run.target_section_id != pending.section_id {
                return Ok(Change::Delayed(pending, None));
            }
            Ok(Change::Accepted(pending, Box::new(run)))
        }
        Err(e) if e.uncertain() => Ok(Change::Delayed(pending, None)),
        Err(e) => {
            account.remove::<Pending>(&pending.key)?;
            if retry { Ok(Change::Rejected(pending, e)) } else { Err(e) }
        }
    }
}

impl Desk {
    pub(in crate::shell) fn accept_run(
        &mut self,
        pending: Pending,
        run: Run,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let id = run.project_id.clone();
        if run.project_id != pending.project_id || run.target_section_id != pending.section_id {
            self.feedback("任务信息不匹配，请重新同步。", true);
            return;
        }
        self.book.pending.retain(|p| p.key != pending.key);
        self.record_acceptance(pending.clone(), run.clone());
        if let Some(draft) = pending.draft_id {
            let selected = self.book.selected == draft;
            self.book.remove(&draft);
            self.book.front(&id);
            if selected {
                self.book.select(&id);
                self.save_selection();
                if self.screen == Screen::Studio {
                    self.form.clear();
                    self.root.focus(w, cx);
                }
            }
        }
        self.project_errors.remove(&id);
        self.refresh_quota();
        self.observe_run(run, false);
        cx.notify();
    }
}
