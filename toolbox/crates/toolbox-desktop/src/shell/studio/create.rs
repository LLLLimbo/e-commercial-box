mod reference;
mod selling;
use super::*;

impl Desk {
    pub(super) fn create(&mut self, d: &Draft, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let tight = f32::from(w.viewport_size().height) < 810.;
        if let Some(intent) = self.book.unresolved(&d.id, None) {
            return c.panel().p(px(20.)).child(self.pending_panel(intent, cx));
        }
        if self.busy.contains(&format!("submit-{}", d.id)) {
            return c
                .panel()
                .p(px(20.))
                .gap(px(14.))
                .child(c.title("正在提交商品资料"))
                .child(self.shimmer("submit-draft", 180., 6., cx))
                .child(c.hint("正在核对图片和资料，可以切换到其他商品。"));
        }
        let busy = self.locked_draft(&d.id);
        let show = self.source_options && !d.sources.is_empty();
        let title = if show { "参考图用途" } else { "商品资料" };
        let mut head = row().flex_shrink_0().child(c.title(title)).child(space());
        if !d.sources.is_empty() {
            head = head.child(
                self.button(
                    "reference",
                    if show { "返回资料" } else { "管理素材" },
                    Tone::Quiet,
                    cx,
                    |s, _, cx| {
                        s.source_options = !s.source_options;
                        cx.notify();
                    },
                )
                .h(px(28.))
                .px(px(4.)),
            );
        }
        let mut form = col()
            .id(if show { "reference-list" } else { "create-form" })
            .flex_1()
            .overflow_y_scroll()
            .gap(px(if tight { 8. } else { 11. }))
            .pr(px(3.));
        if show {
            form = form.child(self.reference(d, w, cx));
        } else {
            form = self.product_fields(form, d, tight, w, cx);
            if !d.sources.is_empty() {
                form = form.child(self.analysis(d, cx));
            }
        }
        let footer = self.submit_footer(d, busy, cx);
        c.panel().p(px(if tight { 16. } else { 20. })).gap(px(12.)).child(head).child(form).child(footer)
    }

    fn submit_footer(&self, d: &Draft, busy: bool, cx: &Context<Self>) -> Div {
        let c = self.c;
        let n = d.total();
        let reason = self.price_check(d, false).err();
        let available = self.quota.map(|q| q.available_quota);
        let low = available.is_some_and(|v| v < i64::from(n));
        let label = if busy {
            "正在提交…".into()
        } else if d.advanced_mode {
            format!("准备文案 · 冻结 {n} 额度")
        } else {
            format!("✧   生成 {n} 张")
        };
        let tone = if busy || reason.is_some() { Tone::Off } else { Tone::Primary };
        let mut message = row().gap(px(4.)).child(if let Some(why) = reason {
            text(why, 12., if low { c.warn } else { c.sub }).flex_1()
        } else {
            c.hint(format!("先冻结 {n} 额度，成功 1 张扣 1"))
        });
        if low {
            message = message.child(
                self.button("redeem", "去兑换", Tone::Quiet, cx, |s, w, cx| s.open_wallet(w, cx)).h(px(24.)),
            );
        }
        col()
            .flex_shrink_0()
            .gap(px(10.))
            .child(message)
            .child(self.button("submit", label, tone, cx, |s, _, cx| s.submit(false, cx)).w_full().h(px(42.)))
    }

    fn counter(&self, label: &'static str, n: u8, max: u8, hero: bool, cx: &Context<Self>) -> Div {
        let c = self.c;
        let step = |inc: bool| {
            let enabled = if inc { n < max } else { n > 0 };
            self.button(
                format!("{label}-{inc}"),
                if inc { "＋" } else { "−" },
                if enabled { Tone::Secondary } else { Tone::Off },
                cx,
                move |s, _, cx| {
                    s.edit_draft(cx, move |d| {
                        let count = if hero { &mut d.hero_count } else { &mut d.detail_count };
                        *count = if inc { (*count + 1).min(max) } else { count.saturating_sub(1) };
                    })
                },
            )
            .size(px(31.))
            .px(px(3.))
            .text_size(px(16.))
        };
        row().w_full().flex_shrink_0().child(text(label, 13., c.text)).child(space()).child(
            row()
                .rounded(px(11.))
                .bg(c.soft)
                .border_1()
                .border_color(c.line)
                .p(px(2.))
                .child(step(false))
                .child(text(format!("{n} 张"), 13., c.text).text_center().w(px(43.)))
                .child(step(true)),
        )
    }

    fn analysis(&self, d: &Draft, cx: &Context<Self>) -> Div {
        let c = self.c;
        let enabled = self.price_check(d, true).is_ok() && !self.locked_draft(&d.id);
        let label = if d.brief.is_none() {
            "免费识别商品".into()
        } else {
            format!("重新识别 · 剩 {} 次", 3u32.saturating_sub(d.reanalyze_count))
        };
        let mut box_ = col().flex_shrink_0().gap(px(7.)).child(
            self.button(
                "analyze",
                label,
                if enabled { Tone::Secondary } else { Tone::Off },
                cx,
                |s, _, cx| s.submit(true, cx),
            )
            .w_full(),
        );
        if let Some(brief) = &d.brief {
            box_ = box_.child(text(brief.product_name.clone(), 14., c.text).font_weight(FontWeight::MEDIUM));
            if let Some(a) = &brief.ozon_analysis {
                for f in &a.facts {
                    box_ = box_.child(c.hint(f.claim.clone()));
                }
                for sp in &a.selling_points {
                    box_ = box_.child(c.hint(format!("{} · {}", sp.feature, sp.benefit)));
                }
            }
            for q in &brief.uncertainties {
                box_ = box_.child(text(format!("待核对 · {q}"), 12., c.warn));
            }
        }
        box_
    }

    fn product_fields(
        &mut self,
        form: Stateful<Div>,
        d: &Draft,
        tight: bool,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) -> Stateful<Div> {
        let c = self.c;
        form.child(text("商品标题", 13., c.text))
            .child(self.field(Field::Title, "商品名称（可选）", d.product.title.clone(), 41., w, cx))
            .child(text("规格与卖点", 13., c.text))
            .child(self.field(
                Field::Spec,
                "如材质、容量、用途",
                d.product.specifications.clone(),
                if tight { 58. } else { 70. },
                w,
                cx,
            ))
            .child(text("视觉要求", 13., c.text))
            .child(self.field(
                Field::Direction,
                "例如，天蓝色背景，突出商品质感",
                d.user_direction.clone(),
                if tight { 58. } else { 70. },
                w,
                cx,
            ))
            .child(self.selling(d, w, cx))
            .child(c.line())
            .child(
                row()
                    .w_full()
                    .flex_shrink_0()
                    .child(text("出图设置", 14., c.text).font_weight(FontWeight::SEMIBOLD))
                    .child(space())
                    .child(c.hint("俄语 · 3:4 · 标准")),
            )
            .child(self.counter("商品卡", d.hero_count, 10, true, cx))
            .child(self.counter("富文本详情", d.detail_count, 20, false, cx))
            .child(
                self.tap("advanced", "生成前确认俄语文案", cx, |s, _, cx| {
                    s.edit_draft(cx, |d| d.advanced_mode = !d.advanced_mode)
                })
                .flex_shrink_0()
                .gap(px(8.))
                .h(px(31.))
                .child(icon(if d.advanced_mode { Icon::SquareCheck } else { Icon::Square }, 17., c.primary))
                .child(text("生成前确认俄语文案", 13., c.text)),
            )
    }
}
