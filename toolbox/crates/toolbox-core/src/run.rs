mod book;
use crate::project::{Section, list};
pub use book::RunBook;
use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "SCREAMING_SNAKE_CASE")]
pub enum Status {
    Pending,
    Running,
    WaitingInput,
    WaitingPrompts,
    Completed,
    Partial,
    Failed,
    Interrupted,
    Canceled,
}

impl Status {
    pub fn active(self) -> bool {
        matches!(self, Self::Pending | Self::Running | Self::WaitingInput | Self::WaitingPrompts)
    }
    pub fn waiting(self) -> bool {
        matches!(self, Self::WaitingInput | Self::WaitingPrompts)
    }
    pub fn label(self) -> &'static str {
        match self {
            Self::Pending => "排队中",
            Self::Running => "生成中",
            Self::WaitingInput => "待补充",
            Self::WaitingPrompts => "待确认文案",
            Self::Completed => "已完成",
            Self::Partial => "部分完成",
            Self::Failed => "生成失败",
            Self::Interrupted => "已中断",
            Self::Canceled => "已取消",
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ActiveRun {
    pub run_id: String,
    pub project_id: String,
    pub status: Status,
    pub run_type: String,
    pub target_section_id: Option<String>,
    pub updated_at: DateTime<Utc>,
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(default, rename_all = "camelCase")]
pub struct Progress {
    pub section_id: String,
    pub order_index: u32,
    pub kind: String,
    pub image_role: String,
    pub title: String,
    pub state: String,
    pub asset_id: Option<String>,
    pub width: u32,
    pub height: u32,
    pub ratio_valid: bool,
    pub no_charge: bool,
}

#[derive(Debug, Clone, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(default)]
pub struct MissingField {
    pub field: String,
    pub question: String,
    pub blocking: bool,
}

#[derive(Debug, Clone, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Run {
    pub id: String,
    pub project_id: String,
    pub run_type: String,
    pub target_section_id: Option<String>,
    pub status: Status,
    #[serde(default)]
    pub queue_position: u32,
    #[serde(default)]
    pub reserved_quota: i64,
    #[serde(default)]
    pub deducted_quota: i64,
    #[serde(default)]
    pub error_code: String,
    #[serde(default, deserialize_with = "list")]
    pub missing_fields: Vec<MissingField>,
    #[serde(default, deserialize_with = "list")]
    pub content_warnings: Vec<String>,
    #[serde(default, deserialize_with = "list")]
    pub sections: Vec<Section>,
    #[serde(default, deserialize_with = "list")]
    pub images: Vec<Progress>,
    #[serde(default)]
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
}

impl Run {
    pub fn ready(&self) -> usize {
        self.images.iter().filter(|i| i.asset_id.is_some()).count()
    }
    pub fn failures(&self) -> usize {
        self.images.iter().filter(|i| i.state == "failed").count()
    }
    pub fn can_resume(&self) -> bool {
        self.status == Status::Interrupted
            && self.reserved_quota > self.deducted_quota
            && !self.images.iter().any(|i| i.state == "uncertain")
    }
    pub fn label(&self) -> String {
        match self.status {
            Status::Pending if self.queue_position > 0 => format!("排队第 {} 位", self.queue_position),
            Status::Running if !self.images.is_empty() => {
                let reserved = usize::try_from(self.reserved_quota).unwrap_or_default();
                format!("已完成 {}/{}", self.ready(), self.images.len().max(reserved))
            }
            Status::Partial => format!("可导出 {} 张 · {} 张失败", self.ready(), self.failures()),
            _ => self.status.label().into(),
        }
    }
}

#[derive(Default, Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CopyPage {
    pub section_id: String,
    pub editable_copy: String,
    pub user_override_note: String,
}

impl From<&Section> for CopyPage {
    fn from(s: &Section) -> Self {
        Self {
            section_id: s.id.clone(),
            editable_copy: s.editable_copy.clone(),
            user_override_note: s.user_override_note.clone(),
        }
    }
}

#[derive(Debug, Clone, Copy, Default, PartialEq, Eq, Serialize, Deserialize)]
pub enum EditMode {
    #[default]
    Repaint,
    Replay,
    Recompose,
}

impl EditMode {
    pub fn path(self) -> &'static str {
        match self {
            Self::Repaint => "repaint",
            Self::Replay => "replay",
            Self::Recompose => "recompose",
        }
    }
    pub fn label(self) -> &'static str {
        match self {
            Self::Repaint => "按要求修改",
            Self::Replay => "原方案重生成",
            Self::Recompose => "换构图",
        }
    }
}
