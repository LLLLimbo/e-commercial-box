mod delivery;
mod draft;
mod import;
mod product;
pub use delivery::*;
pub use draft::*;
pub use product::*;

use chrono::{DateTime, Utc};
use serde::{Deserialize, Deserializer, Serialize};

// A nil slice from Go represents the same empty collection as [].
pub(crate) fn list<'de, D: Deserializer<'de>, T: Deserialize<'de>>(d: D) -> Result<Vec<T>, D::Error> {
    Ok(Option::<Vec<T>>::deserialize(d)?.unwrap_or_default())
}

#[derive(Clone, Debug, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default, rename_all = "camelCase")]
pub struct Project {
    pub id: String,
    pub name: String,
    #[serde(rename = "ozonProduct")]
    pub product: Product,
    #[serde(rename = "ozonReferences", deserialize_with = "list")]
    pub references: Vec<Reference>,
    pub user_direction: String,
    pub hero_count: u8,
    pub detail_count: u8,
    pub advanced_mode: bool,
    pub brief_cache: Option<Brief>,
    pub reanalyze_count: u32,
    pub cover_asset_id: Option<String>,
    pub is_readonly: bool,
    pub expires_at: DateTime<Utc>,
    pub created_at: DateTime<Utc>,
    pub updated_at: DateTime<Utc>,
    #[serde(deserialize_with = "list")]
    pub sections: Vec<Section>,
    #[serde(deserialize_with = "list")]
    pub assets: Vec<Asset>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Availability {
    Online,
    Expiring,
    Local,
    Missing,
}

impl Project {
    pub fn writable(&self, now: DateTime<Utc>) -> bool {
        !self.is_readonly && now < self.expires_at
    }

    pub fn availability(&self, now: DateTime<Utc>, hits: usize) -> Availability {
        if !self.writable(now) {
            if hits > 0 { Availability::Local } else { Availability::Missing }
        } else if self.expires_at - now <= chrono::Duration::hours(48) {
            Availability::Expiring
        } else {
            Availability::Online
        }
    }

    pub fn section(&self, id: &str) -> Option<&Section> {
        self.sections.iter().find(|s| s.id == id)
    }

    pub fn asset(&self, id: &str) -> Option<&Asset> {
        self.assets.iter().chain(self.sections.iter().flat_map(|s| &s.versions)).find(|a| a.id == id)
    }

    pub fn ordered(&self) -> Vec<&Section> {
        let mut items: Vec<_> = self.sections.iter().collect();
        items.sort_by_key(|s| (s.kind == "DETAIL", s.order_index));
        items
    }

    pub fn cover(&self) -> Option<&str> {
        self.cover_asset_id
            .as_deref()
            .or_else(|| self.ordered().into_iter().find_map(|s| s.active().map(|a| a.id.as_str())))
            .or_else(|| self.assets.iter().find(|a| a.kind == "source_main").map(|a| a.id.as_str()))
    }

    pub fn as_draft(&self) -> Draft {
        let mut sources: Vec<_> =
            self.assets.iter().filter(|a| matches!(a.kind.as_str(), "source_main" | "source_ref")).collect();
        sources.sort_by_key(|a| (a.kind != "source_main", a.sort_order));
        let sources = sources
            .into_iter()
            .map(|a| {
                let mut s = Source::remote(&a.id);
                s.name = a.file_name.clone();
                s.bytes = a.file_size;
                s.mime = a.mime_type.clone();
                if let Some(r) = self.references.iter().find(|r| r.asset_id == a.id) {
                    s.reference = r.clone();
                }
                s
            })
            .collect();
        Draft {
            project_id: Some(self.id.clone()),
            product: self.product.clone(),
            sources,
            user_direction: self.user_direction.clone(),
            hero_count: self.hero_count,
            detail_count: self.detail_count,
            advanced_mode: self.advanced_mode,
            brief: self.brief_cache.clone(),
            reanalyze_count: self.reanalyze_count,
            ..Default::default()
        }
    }
}
