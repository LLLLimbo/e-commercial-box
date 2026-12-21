use super::recovery::submit_run;
use super::*;
use chrono::Utc;

pub(in crate::shell) enum Control {
    Cancel,
    Answer(String, bool),
    Confirm(Vec<CopyPage>),
    Resume,
}

impl Desk {
    pub(in crate::shell) fn price_check(&self, d: &Draft, analyze: bool) -> Result<(), String> {
        if self.local_only() {
            return Err("草稿保存在本机，联网后可提交。".into());
        }
        d.validate()?;
        let available = self.quota.map(|q| q.available_quota);
        if analyze {
            if d.brief.is_some() && d.reanalyze_count >= 3 {
                return Err("重新识别次数已用完".into());
            }
            if available.unwrap_or(0) < 1 {
                return Err("识别免费，请至少保留 1 可用额度".into());
            }
        } else {
            d.cost(available)?;
        }
        Ok(())
    }

    pub(in crate::shell) fn submit(&mut self, analyze: bool, cx: &mut Context<Self>) {
        let Some(mut d) = self.book.draft().cloned() else { return };
        if self.locked_draft(&d.id) {
            return;
        }
        if let Err(msg) = self.price_check(&d, analyze) {
            self.feedback(msg, true);
            cx.notify();
            return;
        }
        let api = self.api.clone().unwrap();
        let account = self.account.clone().unwrap();
        let id = d.id.clone();

        self.project_errors.remove(&id);
        let prior_writes = self.flush_drafts();
        self.form.clear();
        self.start(format!("submit-{id}"), async move {
            let result = async {
                prior_writes.await.map_err(|_| ApiError::Input("无法保存本机草稿，未提交任务".into()))?;

                let p = api
                    .prepare(&mut d, |draft| {
                        account.save(draft)?;
                        Ok(())
                    })
                    .await?;
                if analyze {
                    let brief = api.analyze(&p.id).await?;
                    if d.brief.is_some() {
                        d.reanalyze_count += 1;
                    }
                    d.brief = Some(brief);
                    account.save(&d)?;
                    return Ok(Change::Analyzed(Box::new(d.clone()), Box::new(p)));
                }
                let pending = Pending::new(&p.id, None, Some(&id));
                submit_run(&api, &account, pending, false).await
            }
            .await;
            let change = match result {
                Ok(Change::Delayed(pending, _)) => Change::Delayed(pending, Some(Box::new(d))),
                Ok(change) => change,
                Err(e) => Change::SubmitFailed(Box::new(d), e),
            };
            Ok(Msg::Work(change))
        });
        cx.notify();
    }

    pub(in crate::shell) fn refine(&mut self, cx: &mut Context<Self>) {
        let Some(p) = self.book.project() else { return };
        let Some(s) = self.book.section() else { return };
        if self.book.unresolved(&p.id, Some(&s.id)).is_some()
            || self.book.runs.locked(&p.id, &s.id)
            || !p.writable(Utc::now())
        {
            return;
        }
        let mode = self.book.mode;
        let instruction = self.book.view().edits.get(&s.id).cloned().unwrap_or_default();
        if mode == EditMode::Repaint && (s.active().is_none() || instruction.trim().is_empty()) {
            return;
        }
        if mode == EditMode::Recompose && s.image_role != "catalog_main" {
            return;
        }
        if !self.quota.is_some_and(|q| q.available_quota >= 1) {
            self.feedback("可用额度不足", true);
            cx.notify();
            return;
        }
        let api = self.api.clone().unwrap();
        let account = self.account.clone().unwrap();
        let id = p.id.clone();
        let mut pending = Pending::new(&p.id, Some(&s.id), None);
        pending.edit = Some((mode, instruction));
        self.project_errors.remove(&id);
        self.start(format!("refine-{}", s.id), async move {
            let result = submit_run(&api, &account, pending, false).await;
            Ok(Msg::Work(result.unwrap_or_else(|e| Change::Failed(id, e))))
        });
        cx.notify();
    }
    pub(in crate::shell) fn retry_original(&mut self, pending: Pending, cx: &mut Context<Self>) {
        let api = self.api.clone().unwrap();
        let account = self.account.clone().unwrap();
        let id = pending.draft_id.clone().unwrap_or_else(|| pending.project_id.clone());
        self.project_errors.remove(&id);
        self.start(format!("lookup-{}", pending.key), async move {
            let result = submit_run(&api, &account, pending, true).await;
            Ok(Msg::Work(result.unwrap_or_else(|e| Change::Failed(id, e))))
        });
        cx.notify();
    }
}
