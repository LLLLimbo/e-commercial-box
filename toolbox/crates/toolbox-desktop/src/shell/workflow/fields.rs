use super::*;

impl Desk {
    pub(in crate::shell) fn change_field(
        &mut self,
        key: Field,
        value: String,
        _w: &mut Window,
        _cx: &mut Context<Self>,
    ) {
        match key {
            Field::Search => {
                self.search = value;
                self.library_page = 0;
                self.library_scroll.set_offset(point(px(0.), px(0.)));
                if self.sync.next_page > 0 {
                    self.list(self.sync.next_page);
                }
            }
            Field::Title
            | Field::Direction
            | Field::Spec
            | Field::Quantity
            | Field::Member(_)
            | Field::Count(_)
            | Field::Unit(_)
            | Field::Locator(_) => {
                if self.busy.contains(&format!("submit-{}", self.book.selected)) {
                    return;
                }
                self.sync.waiting_first = false;
                if let Some(d) = self.book.drafts.get_mut(&self.book.selected) {
                    update(d, key, value);
                    self.save_draft();
                }
            }
            Field::Answer | Field::Instruction | Field::Copy | Field::Note => {
                let v = self.book.view_mut();
                match key {
                    Field::Answer => v.answer = value,
                    Field::Instruction => {
                        v.edits.insert(v.section_id.clone(), value);
                    }
                    _ => {
                        if let Some(page) = v.copy.iter_mut().find(|p| p.section_id == v.section_id) {
                            if key == Field::Copy {
                                page.editable_copy = value;
                            } else {
                                page.user_override_note = value;
                            }
                        }
                    }
                }
                self.save_view();
            }
            _ => {}
        }
    }

    pub(in crate::shell) fn edit_draft(&mut self, cx: &mut Context<Self>, change: impl FnOnce(&mut Draft)) {
        if self.locked_draft(&self.book.selected) {
            return;
        }
        if let Some(d) = self.book.drafts.get_mut(&self.book.selected) {
            change(d);
            self.sync.waiting_first = false;
            self.save_draft();
            self.project_errors.remove(&self.book.selected);
            cx.notify();
        }
    }
}

fn update(d: &mut Draft, key: Field, v: String) {
    match key {
        Field::Title => d.product.title = v,
        Field::Spec => d.product.specifications = v,
        Field::Quantity => d.product.sale_quantity = v,
        Field::Direction => d.user_direction = v,
        Field::Member(i) | Field::Count(i) | Field::Unit(i) => {
            if let Some(m) = d.product.composition.as_mut().and_then(|c| c.members.get_mut(i)) {
                match key {
                    Field::Member(_) => m.name = v,
                    Field::Count(_) => m.quantity = v.parse().unwrap_or(0),
                    _ => m.unit = v,
                }
            }
        }
        Field::Locator(i) => {
            if let Some(s) = d.sources.get_mut(i) {
                s.reference.locator = v;
            }
        }
        _ => {}
    }
}
