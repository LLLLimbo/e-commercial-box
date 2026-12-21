use super::Book;
use toolbox_core::run::{CopyPage, Run, Status};

impl Book {
    pub fn update_copy(&mut self, run: &Run) -> bool {
        if run.status != Status::WaitingPrompts {
            return false;
        }
        let view = self.ensure_view(&run.project_id);
        let new_run = view.copy_run != run.id;
        if new_run {
            view.copy_run = run.id.clone();
            view.copy.clear();
        }
        let pages: Vec<_> = run
            .sections
            .iter()
            .map(|s| {
                view.copy.iter().find(|p| p.section_id == s.id).cloned().unwrap_or_else(|| CopyPage::from(s))
            })
            .collect();
        let changed = pages != view.copy;
        if changed {
            view.copy = pages;
        }
        if !view.copy.iter().any(|p| p.section_id == view.section_id)
            && let Some(first) = view.copy.first()
        {
            view.section_id = first.section_id.clone();
        }
        new_run || changed
    }
}
