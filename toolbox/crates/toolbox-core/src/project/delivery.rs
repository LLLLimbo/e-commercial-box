use super::{Project, list};
use crate::models::{ExportImageItem, ExportImageKind, ExportProductInfo};
use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Asset {
    pub id: String,
    pub project_id: String,
    pub section_id: Option<String>,
    pub run_id: Option<String>,
    pub kind: String,
    pub sort_order: i32,
    pub version_number: u32,
    pub is_active: bool,
    pub file_name: String,
    pub mime_type: String,
    pub file_size: u64,
    pub width: u32,
    pub height: u32,
    pub ratio_valid: bool,
    pub expires_at: DateTime<Utc>,
    pub created_at: DateTime<Utc>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Section {
    pub id: String,
    pub order_index: u32,
    pub kind: String,
    pub image_role: String,
    pub title: String,
    pub objective: String,
    pub buyer_question: String,
    pub editable_copy: String,
    pub user_override_note: String,
    #[serde(deserialize_with = "list")]
    pub reference_asset_ids: Vec<String>,
    pub current_asset_id: Option<String>,
    #[serde(deserialize_with = "list")]
    pub versions: Vec<Asset>,
}

impl Section {
    pub fn active(&self) -> Option<&Asset> {
        match &self.current_asset_id {
            Some(id) => self.versions.iter().find(|a| &a.id == id),
            None => self.versions.iter().find(|a| a.is_active),
        }
    }

    pub fn preview(&self, id: Option<&str>) -> Option<&Asset> {
        id.and_then(|id| self.versions.iter().find(|a| a.id == id)).or_else(|| self.active())
    }

    pub fn label(&self) -> String {
        if !self.title.is_empty() {
            return self.title.clone();
        }
        match self.image_role.as_str() {
            "catalog_main" => "商品主图".into(),
            "rich_detail" => "详情图".into(),
            _ if self.kind == "DETAIL" => "详情图".into(),
            _ => "商品卡".into(),
        }
    }
}

impl Project {
    pub fn export_items(&self, only_section: Option<&str>) -> Vec<ExportImageItem> {
        self.ordered()
            .into_iter()
            .filter(|s| only_section.is_none_or(|id| s.id == id))
            .filter_map(|s| {
                let a = s.active()?;
                Some(ExportImageItem {
                    asset_id: a.id.clone(),
                    order_index: s.order_index + 1,
                    kind: if s.kind == "DETAIL" { ExportImageKind::Detail } else { ExportImageKind::Hero },
                    image_role: s.image_role.clone(),
                    title: s.label(),
                    file_name: a.file_name.clone(),
                    width: Some(a.width),
                    height: Some(a.height),
                    ratio_valid: Some(a.ratio_valid),
                    presigned_url: None,
                    expected_sha256: None,
                    mime_type: Some(a.mime_type.clone()),
                })
            })
            .collect()
    }

    pub fn export_info(&self) -> ExportProductInfo {
        let p = &self.product;
        ExportProductInfo {
            title: p.title.clone(),
            specifications: p.specifications.clone(),
            sale_quantity: (!p.sale_quantity.is_empty()).then(|| p.sale_quantity.clone()),
            composition_summary: p.composition.as_ref().map(|c| {
                c.members
                    .iter()
                    .map(|m| format!("{} × {}{}", m.name, m.quantity, m.unit))
                    .collect::<Vec<_>>()
                    .join("，")
            }),
        }
    }
}
