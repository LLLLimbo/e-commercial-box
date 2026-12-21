mod copy;
mod library;
mod recovery;
pub use library::Filter;
use std::collections::{BTreeMap, HashSet};
use toolbox_core::{
    local::{Pending, ViewState, Workspace},
    project::{Draft, Project, Section},
    run::{EditMode, RunBook},
};

#[derive(Debug, Default, Clone, Copy, PartialEq, Eq)]
pub enum Layout {
    #[default]
    Single,
    Set,
    Compare,
}

#[derive(Default)]
pub struct Book {
    pub drafts: BTreeMap<String, Draft>,
    pub projects: BTreeMap<String, Project>,
    pub detail: HashSet<String>,
    pub selected: String,
    pub order: Vec<String>,
    pub runs: RunBook,
    pub cached: HashSet<String>,
    pub pending: Vec<Pending>,
    pub layout: Layout,
    pub preview: Option<String>,
    pub mode: EditMode,
    views: BTreeMap<String, ViewState>,
}

impl Book {
    pub fn front(&mut self, id: &str) {
        self.order.retain(|k| k != id);
        self.order.insert(0, id.into());
    }
    pub fn add_draft(&mut self, draft: Draft) {
        self.front(&draft.id);
        self.drafts.insert(draft.id.clone(), draft);
    }
    pub fn receive(&mut self, project: Project) {
        let id = &project.id;
        if self.detail.contains(id) && self.projects[id].updated_at > project.updated_at {
            return;
        }
        if !self.projects.contains_key(id) {
            self.front(id);
        }
        self.detail.insert(id.clone());
        self.projects.insert(id.clone(), project);
        self.validate_selection();
    }

    pub fn summaries(&mut self, items: Vec<Project>) {
        for p in items {
            let id = p.id.clone();
            if !self.order.contains(&id) {
                self.order.push(id.clone())
            }
            if !self.detail.contains(&id) {
                self.projects.insert(id, p);
            } else if let Some(existing) = self.projects.get_mut(&id) {
                existing.is_readonly = p.is_readonly;
                existing.expires_at = p.expires_at;
                existing.name = p.name;
                existing.cover_asset_id = p.cover_asset_id;
            }
        }
    }

    pub fn remove(&mut self, id: &str) {
        self.order.retain(|key| key != id);
        self.detail.remove(id);
        self.projects.remove(id);
        self.drafts.remove(id);
        self.views.remove(id);
        self.runs.forget(id);
        self.pending.retain(|p| p.project_id != id);
        if self.selected == id {
            self.selected.clear()
        }
    }

    pub fn select(&mut self, id: &str) {
        self.selected = id.into();
        self.layout = Layout::Single;
        self.preview = None;
        self.mode = EditMode::default();
        self.view_mut();
        self.validate_selection();
    }

    pub fn draft(&self) -> Option<&Draft> {
        self.drafts.get(&self.selected)
    }
    pub fn ensure_view(&mut self, id: &str) -> &mut ViewState {
        self.views.entry(id.to_string()).or_insert_with(|| ViewState::new(id))
    }
    pub fn project(&self) -> Option<&Project> {
        self.projects.get(&self.selected)
    }
    pub fn view_mut(&mut self) -> &mut ViewState {
        self.views.entry(self.selected.clone()).or_insert_with(|| ViewState::new(&self.selected))
    }
    pub fn view(&self) -> &ViewState {
        static EMPTY: std::sync::LazyLock<ViewState> = std::sync::LazyLock::new(ViewState::default);
        self.views.get(&self.selected).unwrap_or(&EMPTY)
    }
    pub fn section(&self) -> Option<&Section> {
        self.project()?.section(&self.view().section_id)
    }
    pub fn selected_index(&self) -> usize {
        self.project()
            .and_then(|p| p.ordered().iter().position(|s| s.id == self.view().section_id))
            .unwrap_or(0)
    }
    fn validate_selection(&mut self) {
        if self.section().is_none()
            && let Some(p) = self.project()
            && let Some(s) = p.ordered().first()
        {
            let id = s.id.clone();
            self.view_mut().section_id = id;
        }
    }

    pub fn pick(&mut self, index: usize) {
        if let Some(p) = self.project() {
            if let Some(s) = p.ordered().get(index) {
                let id = s.id.clone();
                self.view_mut().section_id = id;
            }
        } else if let Some(d) = self.draft()
            && index < d.sources.len()
        {
            self.view_mut().selected_source = index;
        }
        self.layout = Layout::Single;
        self.mode = EditMode::default();
        self.preview = None;
    }

    pub fn step(&mut self, delta: isize) {
        let (i, n) = if let Some(d) = self.draft() {
            (self.view().selected_source, d.sources.len())
        } else {
            (self.selected_index(), self.project().map_or(0, |p| p.sections.len()))
        };
        if n > 0 {
            self.pick((i as isize + delta).rem_euclid(n as isize) as usize)
        }
    }
    pub fn zoom(&mut self, delta: f32) {
        self.view_mut().zoom = (self.view().zoom + delta).clamp(0.5, 4.)
    }
    pub fn name(&self, id: &str) -> String {
        self.drafts
            .get(id)
            .map(|d| d.name())
            .or_else(|| self.projects.get(id).map(|p| p.name.clone()))
            .unwrap_or_else(|| "新商品".into())
    }
}
