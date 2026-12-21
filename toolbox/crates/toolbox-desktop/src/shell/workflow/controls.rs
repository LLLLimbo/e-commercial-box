use super::*;

impl Desk {
    pub(in crate::shell) fn control(&mut self, action: Control, id: &str, cx: &mut Context<Self>) {
        let Some(run) = self.book.runs.get(id) else { return };
        let api = self.api.clone().unwrap();
        let r = id.to_owned();
        let project = run.project_id.clone();
        let resumed = matches!(action, Control::Resume);
        if resumed && !run.can_resume() {
            return;
        }
        self.start(format!("control-{id}"), async move {
            let result = match action {
                Control::Answer(v, skip) => api.answer(&r, &v, skip).await,
                Control::Confirm(pages) => api.confirm(&r, &pages).await,
                Control::Cancel => api.cancel(&r).await,
                Control::Resume => api.resume(&r).await,
            };
            let change = match result {
                Ok(run) => Change::Progress(Box::new(run), resumed),
                Err(e) => Change::Failed(project, e),
            };
            Ok(Msg::Work(change))
        });
        cx.notify();
    }

    pub(in crate::shell) fn activate(&mut self, cx: &mut Context<Self>) {
        let Some(asset) = self.book.preview.clone() else { return };
        let project = self.book.selected.clone();
        let section = self.book.view().section_id.clone();
        let api = self.api.clone().unwrap();
        self.start(format!("refine-{section}"), async move {
            api.activate(&section, &asset).await?;
            Ok(Msg::Work(Change::Activated(project)))
        });
        cx.notify();
    }

    pub(in crate::shell) fn clone_product(&mut self, cx: &mut Context<Self>) {
        let api = self.api.clone().unwrap();
        let id = self.book.selected.clone();
        self.start(format!("clone-{id}"), async move {
            let p = api.clone_project(&id, &uuid::Uuid::new_v4().to_string()).await?;
            Ok(Msg::Work(Change::Cloned(Box::new(p))))
        });
        cx.notify();
    }
}
