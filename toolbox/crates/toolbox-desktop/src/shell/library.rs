use super::*;

const PAGE_SIZE: usize = 12;

impl Desk {
    pub(super) fn open_library(&mut self, filter: Filter, w: &mut Window, cx: &mut Context<Self>) {
        if self.filter != filter {
            self.filter = filter;
            self.library_page = 0;
            self.library_scroll = ScrollHandle::new();
        }
        self.route(Screen::Library, w, cx);
        self.list(1);
    }

    pub(super) fn library(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let c = self.c;
        let mut header = self.library_filters(w, cx);
        let ids = self.book.rows(self.filter, &self.search);
        let count = ids.len();
        let pages = count.div_ceil(PAGE_SIZE).max(1);
        self.library_page = self.library_page.min(pages - 1);
        let start = self.library_page * PAGE_SIZE;
        header = header.child(space()).child(c.hint(format!("已加载 {count} 件")));
        let mut list =
            col().flex_1().id("works").track_scroll(&self.library_scroll).overflow_y_scroll().gap(px(5.));
        for id in ids.iter().skip(start).take(PAGE_SIZE) {
            list = list.child(self.library_row(id, cx));
        }
        if count == 0 {
            list = list.child(
                col()
                    .flex_1()
                    .items_center()
                    .justify_center()
                    .gap(px(12.))
                    .child(icon(Icon::Images, 38., c.sub))
                    .child(c.title(if self.filter == Filter::Todo {
                        "没有待处理的商品"
                    } else {
                        "没有找到商品"
                    }))
                    .child(c.hint("可以切换筛选条件，或新建一件商品。")),
            );
        }
        let footer = self.library_paging(start, pages, cx);
        c.panel()
            .p(px(22.))
            .gap(px(16.))
            .child(header)
            .child(c.line())
            .child(list)
            .child(c.line())
            .child(footer)
    }
    fn library_row(&mut self, id: &str, cx: &Context<Self>) -> Div {
        let c = self.c;
        let shot = self.thumb(self.cover(id), 48., 64.);
        let name = self.book.name(id);
        let status = self.status(id);
        let tint = if self.book.runs.waiting(id).is_some() { c.warn } else { c.sub };
        let info = match self.book.projects.get(id) {
            Some(p) => {
                let date = p.updated_at.with_timezone(&chrono::Local).format("%Y-%m-%d").to_string();
                let local = if self.book.detail.contains(id) {
                    format!("  ·  已缓存 {} 张", self.book.hits(p))
                } else {
                    String::new()
                };
                format!("{date}  ·  商品卡 {} 张  ·  详情 {} 张{local}", p.hero_count, p.detail_count)
            }
            None => "保存在本机".into(),
        };
        let open = id.to_string();
        let remove = open.clone();
        let mut line = row().gap(px(10.)).h(px(84.)).w_full().flex_shrink_0();
        line = line.child(
            self.tap(format!("open-{id}"), name.clone(), cx, move |s, w, cx| s.select(&open, w, cx))
                .flex_1()
                .p(px(9.))
                .gap(px(15.))
                .hover(|b| b.bg(c.soft))
                .child(shot)
                .child(
                    col()
                        .gap(px(5.))
                        .flex_1()
                        .child(text(name, 15., c.text).font_weight(FontWeight::SEMIBOLD).truncate())
                        .child(c.hint(info).truncate()),
                )
                .child(c.badge(status, tint))
                .child(icon(Icon::ChevronRight, 17., c.sub)),
        );
        let busy = self.book.runs.active(id).next().is_some() || self.locked_draft(id);
        if !busy && (!self.local_only() || self.book.drafts.get(id).is_some_and(|d| d.project_id.is_none())) {
            line = line.child(
                self.tap(format!("remove-{id}"), "删除作品", cx, move |s, _, cx| {
                    s.modal = Some(Dialog::Delete(remove.clone()));
                    cx.notify()
                })
                .size(px(36.))
                .justify_center()
                .hover(|v| v.bg(c.soft))
                .child(icon(Icon::Trash, 16., c.sub)),
            );
        }
        line
    }

    fn library_filters(&mut self, w: &mut Window, cx: &mut Context<Self>) -> Div {
        let mut header =
            row().gap(px(6.)).flex_shrink_0().child(div().w(px(270.)).mr(px(12.)).child(self.field(
                Field::Search,
                "查找商品名称",
                self.search.clone(),
                40.,
                w,
                cx,
            )));
        for kind in [Filter::All, Filter::Todo, Filter::Expiring, Filter::Local] {
            let tone = if self.filter == kind { Tone::Selected } else { Tone::Secondary };
            header = header.child(self.button(
                format!("filter-{}", kind.label()),
                kind.label(),
                tone,
                cx,
                move |s, _, cx| {
                    s.filter = kind;
                    s.library_page = 0;
                    s.library_scroll = ScrollHandle::new();
                    if s.sync.next_page > 0 {
                        s.list(s.sync.next_page);
                    }
                    cx.notify();
                },
            ));
        }
        header
    }

    fn library_paging(&self, start: usize, pages: usize, cx: &Context<Self>) -> Div {
        let has_more = self.sync.next_page > 0;
        row()
            .flex_shrink_0()
            .gap(px(12.))
            .justify_end()
            .child(self.button(
                "prev",
                "上一页",
                if start > 0 { Tone::Secondary } else { Tone::Off },
                cx,
                |s, _, cx| {
                    s.library_page = s.library_page.saturating_sub(1);
                    s.library_scroll = ScrollHandle::new();
                    cx.notify();
                },
            ))
            .child(self.c.hint(format!("{} / {pages}", self.library_page + 1)))
            .child(self.button(
                "next",
                "下一页",
                if self.library_page + 1 < pages || has_more { Tone::Secondary } else { Tone::Off },
                cx,
                move |s, _, cx| {
                    if s.library_page + 1 == pages && has_more {
                        s.list(s.sync.next_page);
                    } else {
                        s.library_page += 1;
                    }
                    s.library_scroll = ScrollHandle::new();
                    cx.notify()
                },
            ))
    }
}
