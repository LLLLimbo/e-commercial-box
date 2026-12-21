#[derive(Debug, Default, Clone, Copy, PartialEq, Eq)]
pub enum Filter {
    #[default]
    All,
    Todo,
    Expiring,
    Local,
}
impl Filter {
    pub fn label(self) -> &'static str {
        match self {
            Self::All => "全部",
            Self::Todo => "待处理",
            Self::Expiring => "即将到期",
            Self::Local => "本机可用",
        }
    }
}

use super::*;
use chrono::{Duration, Utc};

impl Book {
    pub fn hits(&self, p: &Project) -> usize {
        p.sections.iter().filter_map(|s| s.active()).filter(|a| self.cached.contains(&a.id)).count()
    }

    pub fn rows(&self, filter: Filter, search: &str) -> Vec<String> {
        let hidden: HashSet<_> = self.drafts.values().filter_map(|d| d.project_id.as_ref()).collect();
        let query = search.trim().to_lowercase();
        let now = Utc::now();
        self.order
            .iter()
            .filter(|&id| {
                if hidden.contains(id) || !self.name(id).to_lowercase().contains(&query) {
                    return false;
                }
                let project = self.projects.get(id);
                match filter {
                    Filter::All => true,
                    Filter::Todo => {
                        self.runs.waiting(id).is_some()
                            || self
                                .pending
                                .iter()
                                .any(|p| p.project_id == *id || p.draft_id.as_ref() == Some(id))
                    }
                    Filter::Expiring => {
                        project.is_some_and(|p| p.writable(now) && p.expires_at - now <= Duration::hours(48))
                    }
                    Filter::Local => project.is_some_and(|p| self.hits(p) > 0),
                }
            })
            .cloned()
            .collect()
    }
}
