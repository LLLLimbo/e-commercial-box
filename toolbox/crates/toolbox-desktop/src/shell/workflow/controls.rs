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
            Ok(Msg::Work(Change::Activated { project, section, asset }))
        });
        cx.notify();
    }

    pub(in crate::shell) fn clone_product(&mut self, cx: &mut Context<Self>) {
        let api = self.api.clone().unwrap();
        let id = self.book.selected.clone();
        self.start(format!("clone-{id}"), async move {
            let change = match api.clone_project(&id, &uuid::Uuid::new_v4().to_string()).await {
                Ok(p) => Change::Cloned(id, Box::new(p)),
                Err(e) => Change::Failed(id, e),
            };
            Ok(Msg::Work(change))
        });
        cx.notify();
    }
    pub(super) fn clone_ready(
        &mut self,
        origin: &str,
        project: Project,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let draft = project.as_draft();
        let id = draft.id.clone();
        self.receive_project(project);
        self.save(draft.clone());
        self.book.add_draft(draft);
        if self.screen == Screen::Studio && self.book.selected == origin && self.modal.is_none() {
            self.select(&id, w, cx);
        }
    }

    pub(super) fn activation_done(&mut self, id: String, section: String, asset: String) {
        if self.book.selected == id
            && self.book.view().section_id == section
            && self.book.preview.as_ref() == Some(&asset)
        {
            self.book.preview = None;
            self.book.layout = Mode::Single;
        }
        self.load_project(&id);
    }
}
