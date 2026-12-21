use super::*;

impl Desk {
    pub(super) fn reference(&mut self, d: &Draft, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let i = self.book.view().selected_source.min(d.sources.len() - 1);
        let r = &d.sources[i].reference;
        let mut form = col().flex_shrink_0().gap(px(10.)).child(c.hint(format!(
            "第 {} 张 · {}",
            i + 1,
            d.sources[i].name
        )));
        if i == 0 {
            form = form
                .child(text("主参考图 · 同款整体", 14., c.text))
                .child(c.hint("从下方缩略图选择其他图片，可以更换主图。"));
        } else {
            let mut list = row().flex_wrap().gap(px(6.));
            for role in Use::ALL {
                let tone = if role == r.role { Tone::Selected } else { Tone::Secondary };
                list = list.child(
                    self.button(role.label(), role.label(), tone, cx, move |s, _, cx| {
                        s.edit_draft(cx, |d| d.sources[i].reference.set_role(role))
                    })
                    .h(px(32.))
                    .px(px(9.)),
                );
            }
            form = form.child(list);
            match r.role {
                Use::Evidence => form = form.child(c.hint("只核对文字参数，不参与画面生成。")),
                Use::Variant => {
                    form = form.child(self.button(
                        "variant",
                        if r.variant_confirmed {
                            "✓  已确认使用此变体"
                        } else {
                            "确认此变体可用于画面"
                        },
                        Tone::Secondary,
                        cx,
                        move |s, _, cx| {
                            s.edit_draft(cx, |d| d.sources[i].reference.variant_confirmed ^= true)
                        },
                    ))
                }
                Use::BundleMember => {
                    form = self.member_reference(form, d, i, w, cx);
                }
                _ => {}
            }
            form = form.child(self.button("main", "设为主图", Tone::Selected, cx, move |s, _, cx| {
                s.alter_source(i, false, cx)
            }));
        }
        form.child(self.button("remove", "移除这张图", Tone::Secondary, cx, move |s, _, cx| {
            s.alter_source(i, true, cx)
        }))
    }

    fn member_reference(
        &mut self,
        mut form: Div,
        d: &Draft,
        i: usize,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Div {
        let c = self.c;
        let r = &d.sources[i].reference;
        if let Some(comp) = &d.product.composition {
            for m in &comp.members {
                let id = m.id.clone();
                let active = r.member_ids.contains(&id);
                form = form.child(self.button(
                    format!("member-{id}"),
                    m.name.clone(),
                    if active { Tone::Selected } else { Tone::Secondary },
                    cx,
                    move |s, _, cx| {
                        s.edit_draft(cx, |d| {
                            let ids = &mut d.sources[i].reference.member_ids;
                            if active {
                                ids.retain(|x| x != &id);
                            } else {
                                ids.push(id.clone());
                            }
                        })
                    },
                ))
            }
            form = form.child(self.field(
                Field::Locator(i),
                "图中位置，如左上角",
                r.locator.clone(),
                41.,
                w,
                cx,
            ));
        } else {
            form = form.child(c.hint("请先在售卖形式中填写套装成员。"))
        }
        form
    }
}
