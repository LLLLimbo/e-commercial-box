use super::*;

impl Desk {
    pub(in crate::shell) fn list(&mut self, page: usize) {
        if self.local_only() {
            return;
        }
        let api = self.api.clone().unwrap();
        self.start(format!("list-{page}"), async move {
            Ok(Msg::Sync(Change::Listed(api.projects(page).await?)))
        });
    }

    pub(in crate::shell) fn load_project(&mut self, id: &str) {
        if self.local_only() {
            return;
        }
        let tag = format!("project-{id}");
        if self.busy.contains(&tag) {
            self.sync.reload.insert(id.to_owned());
            return;
        }
        let api = self.api.clone().unwrap();
        let id = id.to_owned();
        self.start(tag, async move {
            let p = api.project(&id).await.map(Box::new);
            Ok(Msg::Sync(Change::Project(id, p)))
        });
    }

    pub(in crate::shell) fn receive_project(&mut self, p: Project) {
        if self.book.detail.contains(&p.id) && self.book.projects[&p.id].updated_at > p.updated_at {
            return;
        }
        self.save(p.clone());
        self.prefetch(&p);
        self.book.receive(p);
    }

    pub(super) fn listed(&mut self, page: Page<Project>, w: &mut Window, cx: &mut Context<Self>) {
        self.sync.total = page.total;
        self.sync.next_page =
            if !page.items.is_empty() && page.page * 50 < page.total { page.page + 1 } else { 0 };
        let first = page.items.first().map(|p| p.id.clone());
        self.book.summaries(page.items);
        if self.sync.waiting_first {
            self.sync.waiting_first = false;
            if self.screen == Screen::Studio
                && self.book.draft().is_some_and(|d| {
                    d.sources.is_empty() && d.product == Default::default() && d.user_direction.is_empty()
                })
                && let Some(id) = first
            {
                let prev = self.book.selected.clone();
                self.book.remove(&prev);
                self.select(&id, w, cx);
            }
        }
        if !self.search.is_empty() && self.sync.next_page > 0 {
            self.list(self.sync.next_page);
        }
    }
}
