use super::*;
impl Book {
    pub fn restore(state: Workspace) -> Self {
        let mut book = Self { views: state.views, pending: state.pending, ..Default::default() };
        for p in state.projects.into_iter().rev() {
            book.receive(p);
        }
        for r in state.runs {
            book.update_copy(&r);
            if r.status.active() && !book.order.contains(&r.project_id) {
                book.front(&r.project_id);
            }
            book.runs.apply(r);
        }
        for d in state.drafts.into_iter().rev() {
            book.add_draft(d);
        }
        let id = if book.order.contains(&state.selected) {
            state.selected
        } else {
            book.order.first().cloned().unwrap_or_default()
        };
        if !id.is_empty() {
            book.select(&id);
        }
        book
    }

    pub fn unresolved(&self, item: &str, section: Option<&str>) -> Option<&Pending> {
        self.pending.iter().find(|intent| {
            intent.section_id.as_deref() == section
                && intent.draft_id.as_deref().unwrap_or(&intent.project_id) == item
        })
    }
}
