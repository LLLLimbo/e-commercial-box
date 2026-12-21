use super::list;
use serde::{Deserialize, Serialize};
use uuid::Uuid;

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Product {
    pub title: String,
    #[serde(rename = "attributes", alias = "specifications")]
    pub specifications: String,
    pub sale_quantity: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub composition: Option<Composition>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct Member {
    pub id: String,
    pub name: String,
    pub quantity: u32,
    pub unit: String,
}

impl Member {
    pub fn new(name: &str) -> Self {
        Self { id: Uuid::new_v4().to_string(), name: name.into(), quantity: 1, unit: "件".into() }
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Sale {
    #[default]
    Single,
    Multipack,
    Bundle,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct Composition {
    pub kind: Sale,
    pub members: Vec<Member>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Role {
    #[default]
    SameProduct,
    Angle,
    Detail,
    Evidence,
    Variant,
    BundleMember,
    Excluded,
}

impl Role {
    pub const ALL: [Self; 7] = [
        Self::SameProduct,
        Self::Angle,
        Self::Detail,
        Self::Evidence,
        Self::Variant,
        Self::BundleMember,
        Self::Excluded,
    ];
    pub fn label(self) -> &'static str {
        match self {
            Self::SameProduct => "同款整体",
            Self::Angle => "其他角度",
            Self::Detail => "局部细节",
            Self::Evidence => "参数证据",
            Self::Variant => "其他变体",
            Self::BundleMember => "套装成员",
            Self::Excluded => "排除",
        }
    }
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Reference {
    pub asset_id: String,
    pub role: Role,
    pub reason: String,
    pub variant_confirmed: bool,
    #[serde(deserialize_with = "list")]
    pub member_ids: Vec<String>,
    pub locator: String,
}

impl Reference {
    pub fn set_role(&mut self, role: Role) {
        self.role = role;
        self.variant_confirmed = false;
        self.member_ids.clear();
        self.locator.clear();
    }
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Brief {
    pub product_name: String,
    pub category: String,
    #[serde(deserialize_with = "list")]
    pub uncertainties: Vec<String>,
    pub ozon_analysis: Option<Analysis>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Analysis {
    pub identity: String,
    #[serde(deserialize_with = "list")]
    pub facts: Vec<Fact>,
    #[serde(deserialize_with = "list")]
    pub selling_points: Vec<SellingPoint>,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
pub struct Fact {
    pub claim: String,
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct SellingPoint {
    pub feature: String,
    pub benefit: String,
}
