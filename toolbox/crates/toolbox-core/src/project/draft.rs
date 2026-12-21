mod validate;
use super::{Brief, Composition, Member, Product, Reference, Role, Sale};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};
use std::path::PathBuf;
use uuid::Uuid;

pub const FILE_LIMIT: u64 = 20 * 1024 * 1024;
pub const TOTAL_LIMIT: u64 = 300 * 1024 * 1024;

#[derive(Debug, Clone, Default, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct Source {
    pub name: String,
    pub path: Option<PathBuf>,
    pub bytes: u64,
    pub mime: String,
    pub reference: Reference,
}

impl Source {
    pub fn remote(id: &str) -> Self {
        Self { reference: Reference { asset_id: id.into(), ..Default::default() }, ..Default::default() }
    }
    pub fn uploaded(&self) -> bool {
        !self.reference.asset_id.is_empty()
    }
}

#[derive(Clone, Debug, Serialize, Deserialize, PartialEq, Eq)]
#[serde(default)]
pub struct Draft {
    pub id: String,
    pub project_id: Option<String>,
    pub product: Product,
    pub user_direction: String,
    pub hero_count: u8,
    pub detail_count: u8,
    pub advanced_mode: bool,
    pub sources: Vec<Source>,
    pub brief: Option<Brief>,
    pub reanalyze_count: u32,
}

impl Default for Draft {
    fn default() -> Self {
        Self {
            id: Uuid::new_v4().to_string(),
            project_id: None,
            product: Product::default(),
            user_direction: String::new(),
            hero_count: 5,
            detail_count: 0,
            advanced_mode: false,
            sources: vec![],
            brief: None,
            reanalyze_count: 0,
        }
    }
}

impl Draft {
    pub fn total(&self) -> u32 {
        u32::from(self.hero_count) + u32::from(self.detail_count)
    }
    pub fn name(&self) -> String {
        let title = self.product.title.trim();
        if title.is_empty() {
            self.sources
                .first()
                .and_then(|s| std::path::Path::new(&s.name).file_stem())
                .and_then(|s| s.to_str())
                .unwrap_or("新商品")
                .chars()
                .take(80)
                .collect()
        } else {
            title.chars().take(80).collect()
        }
    }
    pub fn import_pasted(&mut self, path: PathBuf) -> Vec<String> {
        let index = self.sources.len();
        let errors = self.import(vec![path]);
        if let Some(source) = self.sources.get_mut(index) {
            source.name = "粘贴的商品图.png".to_owned();
        }
        errors
    }

    pub fn cost(&self, balance: Option<i64>) -> Result<u32, String> {
        let available = balance.ok_or("正在同步额度")?;
        if available < i64::from(self.total()) {
            return Err(format!("还差 {} 额度", i64::from(self.total()) - available));
        }
        Ok(self.total())
    }

    pub fn set_sale(&mut self, kind: Sale) {
        if self.sale() == kind {
            return;
        }
        let mut members = vec![Member::new(&self.product.title)];
        if kind == Sale::Bundle {
            members.push(Member::new(""))
        }
        if kind == Sale::Multipack {
            members[0].quantity = 2
        }
        self.product.composition = (kind != Sale::Single).then_some(Composition { kind, members });
        self.product.sale_quantity.clear();
        for s in &mut self.sources {
            if s.reference.role == Role::BundleMember {
                s.reference.set_role(Role::SameProduct);
            }
        }
    }

    pub fn sale(&self) -> Sale {
        self.product.composition.as_ref().map(|c| c.kind).unwrap_or_default()
    }

    pub fn detach(&mut self) -> Result<(), String> {
        if self.sources.iter().any(|s| s.path.is_none()) {
            return Err("请先将原图保存到本机".into());
        }
        self.project_id = None;
        self.brief = None;
        self.reanalyze_count = 0;
        for source in &mut self.sources {
            source.reference.asset_id.clear();
        }
        Ok(())
    }

    pub fn make_main(&mut self, i: usize) -> Result<(), String> {
        if i >= self.sources.len() {
            return Err("请选择商品图".into());
        }
        if i == 0 {
            return Ok(());
        }
        self.detach()?;
        self.sources.swap(0, i);
        self.sources[0].reference.set_role(Role::SameProduct);
        Ok(())
    }

    pub fn payload(&self, patch: bool) -> Value {
        let mut data = json!({"name":self.name(),"ozonProduct":self.product,"heroCount":self.hero_count,
            "detailCount":self.detail_count,"advancedMode":self.advanced_mode,"userDirection":self.user_direction});
        if patch {
            let mut refs: Vec<_> = self.sources.iter().map(|s| s.reference.clone()).collect();
            if let Some(first) = refs.first_mut() {
                first.set_role(Role::SameProduct);
            }
            data["ozonReferences"] = json!(refs);
        }
        data
    }
}
