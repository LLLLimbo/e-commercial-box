use super::*;
impl Draft {
    pub fn validate(&self) -> Result<(), String> {
        if self.sources.is_empty() {
            return Err("请先添加商品图".into());
        }
        if self.hero_count > 10 || self.detail_count > 20 || self.total() == 0 {
            return Err("商品卡 0–10 张，详情图 0–20 张，合计至少 1 张".into());
        }
        if self.sources.iter().any(|s| s.bytes > FILE_LIMIT)
            || self.sources.iter().map(|s| s.bytes).sum::<u64>() > TOTAL_LIMIT
        {
            return Err("单图上限 20 MB，每件商品上限 300 MB".into());
        }
        if self.product.title.chars().count() > 2000 || self.product.specifications.chars().count() > 12000 {
            return Err("标题最多 2000 字，规格最多 12000 字".into());
        }
        if let Some(c) = &self.product.composition {
            if (c.kind == Sale::Multipack && c.members.len() != 1)
                || (c.kind == Sale::Bundle && c.members.len() < 2)
            {
                return Err("请检查套装成员数量".into());
            }
            if c.members
                .iter()
                .any(|m| m.quantity == 0 || m.unit.trim().is_empty() || m.name.trim().is_empty())
            {
                return Err("请填写每个成员的名称、数量和单位".into());
            }
        }
        for s in self.sources.iter().skip(1) {
            let r = &s.reference;
            if r.role == Role::BundleMember
                && (r.member_ids.is_empty()
                    || !self
                        .product
                        .composition
                        .as_ref()
                        .is_some_and(|c| r.member_ids.iter().all(|id| c.members.iter().any(|m| &m.id == id))))
            {
                return Err("请为套装参考图选择对应成员".into());
            }
        }
        Ok(())
    }
}
