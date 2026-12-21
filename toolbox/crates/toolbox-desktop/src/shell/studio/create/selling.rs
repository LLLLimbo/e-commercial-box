use super::*;

impl Desk {
    pub(super) fn selling(&mut self, d: &Draft, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let label = match d.sale() {
            Sale::Single => "常规商品",
            Sale::Multipack => "同款多件",
            Sale::Bundle => "组合套装",
        };
        let mut box_ = col().flex_shrink_0().gap(px(8.)).child(
            self.tap("selling", "售卖形式与数量", cx, |s, _, cx| {
                s.expanded = !s.expanded;
                cx.notify()
            })
            .w_full()
            .h(px(30.))
            .child(text("售卖形式与数量", 13., c.text))
            .child(space())
            .child(c.hint(label))
            .child(icon(
                if self.expanded { Icon::ChevronUp } else { Icon::ChevronDown },
                15.,
                c.sub,
            )),
        );
        if !self.expanded {
            return box_;
        }
        box_ = box_.child(self.sale_tabs(d, cx));
        let Some(comp) = &d.product.composition else {
            return box_.child(self.field(
                Field::Quantity,
                "售卖数量，未知时留空",
                d.product.sale_quantity.clone(),
                38.,
                w,
                cx,
            ));
        };
        for (i, m) in comp.members.iter().enumerate() {
            box_ = box_.child(self.member_fields(i, m, comp.members.len() > 2, w, cx));
        }
        if d.sale() == Sale::Bundle {
            box_ =
                box_.child(self.button("add-member", "＋ 添加成员", Tone::Secondary, cx, |s, _, cx| {
                    s.edit_draft(cx, |d| {
                        if let Some(c) = d.product.composition.as_mut() {
                            c.members.push(Member::new(""));
                        }
                    })
                }));
        }
        box_
    }

    fn sale_tabs(&self, d: &Draft, cx: &Context<Self>) -> Div {
        let c = self.c;
        let mut tabs = row().bg(c.soft).rounded(px(11.)).p(px(3.));
        for (k, name) in
            [(Sale::Single, "常规商品"), (Sale::Multipack, "同款多件"), (Sale::Bundle, "组合套装")]
        {
            let active = d.sale() == k;
            tabs = tabs.child(
                self.switch(name, name, active, cx, move |s, _, cx| {
                    s.form.clear();
                    s.edit_draft(cx, |d| d.set_sale(k))
                })
                .flex_1()
                .px(px(2.))
                .child(text(name, 12., if active { c.primary } else { c.sub })),
            );
        }
        tabs
    }

    fn member_fields(
        &mut self,
        i: usize,
        m: &Member,
        removable: bool,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        let mut member = row()
            .gap(px(4.))
            .child(div().flex_1().min_w_0().child(self.field(
                Field::Member(i),
                "成员名称",
                m.name.clone(),
                38.,
                w,
                cx,
            )))
            .child(div().w(px(52.)).child(self.field(
                Field::Count(i),
                "数量",
                m.quantity.to_string(),
                38.,
                w,
                cx,
            )))
            .child(div().w(px(50.)).child(self.field(Field::Unit(i), "单位", m.unit.clone(), 38., w, cx)));
        if removable {
            member = member.child(
                self.tap(format!("remove-{i}"), "移除成员", cx, move |s, _, cx| {
                    s.form.clear();
                    s.edit_draft(cx, |d| {
                        if let Some(comp) = d.product.composition.as_mut() {
                            let id = comp.members.remove(i).id;
                            for item in &mut d.sources {
                                item.reference.member_ids.retain(|k| *k != id);
                            }
                        }
                    });
                })
                .child(icon(Icon::X, 14., c.sub)),
            );
        }
        member
    }
}
