use super::*;
#[derive(Debug, Clone, Default, Serialize, Deserialize)]
pub struct RunBook(BTreeMap<String, Run>);

impl RunBook {
    pub fn apply(&mut self, run: Run) -> bool {
        if let Some(prev) = self.0.get(&run.id)
            && (prev == &run
                || prev.project_id != run.project_id
                || !prev.status.active()
                || prev.updated_at > run.updated_at
                || (prev.updated_at == run.updated_at && prev.ready() > run.ready()))
        {
            return false;
        }
        self.0.insert(run.id.clone(), run);
        true
    }

    pub fn resume(&mut self, run: Run) -> bool {
        if self.0.get(&run.id).is_some_and(|r| r.can_resume() && r.project_id == run.project_id) {
            self.0.remove(&run.id);
        }
        self.apply(run)
    }

    pub fn forget(&mut self, project: &str) {
        self.0.retain(|_, r| r.project_id != project);
    }
    pub fn get(&self, id: &str) -> Option<&Run> {
        self.0.get(id)
    }
    pub fn all(&self) -> impl Iterator<Item = &Run> {
        self.0.values()
    }
    pub fn for_project<'a>(&'a self, project: &'a str) -> impl Iterator<Item = &'a Run> {
        self.all().filter(move |r| r.project_id == project)
    }
    pub fn active<'a>(&'a self, project: &'a str) -> impl Iterator<Item = &'a Run> {
        self.for_project(project).filter(|r| r.status.active())
    }
    pub fn waiting<'a>(&'a self, project: &'a str) -> Option<&'a Run> {
        self.active(project).find(|r| r.status.waiting())
    }
    pub fn latest<'a>(&'a self, project: &'a str) -> Option<&'a Run> {
        self.for_project(project).max_by_key(|r| (r.status.waiting(), r.status.active(), r.updated_at))
    }
    pub fn locked(&self, project: &str, section: &str) -> bool {
        self.active(project).any(|r| r.target_section_id.as_deref().is_none_or(|s| s == section))
    }
}
