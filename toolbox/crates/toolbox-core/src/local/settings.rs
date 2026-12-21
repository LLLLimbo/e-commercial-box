use crate::run::CopyPage;
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

#[derive(Clone, Debug, Serialize, Deserialize, PartialEq)]
#[serde(default)]
pub struct ViewState {
    pub id: String,
    pub section_id: String,
    pub zoom: f32,
    pub selected_source: usize,
    pub edits: BTreeMap<String, String>,
    pub answer: String,
    pub copy: Vec<CopyPage>,
    pub copy_run: String,
}

impl Default for ViewState {
    fn default() -> Self {
        Self {
            id: String::new(),
            section_id: String::new(),
            zoom: 1.,
            selected_source: 0,
            edits: BTreeMap::new(),
            answer: String::new(),
            copy: vec![],
            copy_run: String::new(),
        }
    }
}
impl ViewState {
    pub fn new(id: &str) -> Self {
        Self { id: id.into(), ..Default::default() }
    }
}

#[derive(Clone, Debug, Serialize, Deserialize)]
pub struct Pending {
    pub key: String,
    pub project_id: String,
    pub section_id: Option<String>,
    pub draft_id: Option<String>,
    #[serde(default)]
    pub edit: Option<(crate::run::EditMode, String)>,
    pub started: chrono::DateTime<chrono::Utc>,
}
impl Pending {
    pub fn new(project: &str, section: Option<&str>, draft: Option<&str>) -> Self {
        Self {
            key: uuid::Uuid::new_v4().to_string(),
            project_id: project.into(),
            section_id: section.map(str::to_owned),
            draft_id: draft.map(str::to_owned),
            edit: None,
            started: chrono::Utc::now(),
        }
    }
}
