use super::*;
use tokio::task::spawn_blocking;

impl Desk {
    pub(in crate::shell) fn choose_sources(
        &mut self,
        index: Option<usize>,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let id = self.book.selected.clone();
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: true,
            directories: false,
            multiple: index.is_none(),
            prompt: Some("选择商品图".into()),
        });
        cx.spawn_in(w, async move |this, cx| {
            if let Ok(Ok(Some(paths))) = rx.await {
                let _ = this.update_in(cx, |s, _, cx| {
                    if id == s.book.selected {
                        s.import(paths, index, cx)
                    }
                });
            }
        })
        .detach()
    }

    pub(in crate::shell) fn import(
        &mut self,
        paths: Vec<PathBuf>,
        index: Option<usize>,
        cx: &mut Context<Self>,
    ) {
        if self.screen != Screen::Studio || self.modal.is_some() || paths.is_empty() {
            return;
        }
        let Some(mut draft) = self.book.draft().cloned() else { return };
        if self.locked_draft(&draft.id) {
            return;
        }
        self.sync.waiting_first = false;
        self.start(format!("import-{}", draft.id), async move {
            spawn_blocking(move || {
                let errors = match index {
                    None => draft.import(paths),
                    Some(i) => draft.relocate(i, &paths[0]).err().into_iter().collect(),
                };
                Ok(Msg::Work(Change::Sources(Box::new(draft), errors, index)))
            })
            .await?
        });
        cx.notify();
    }

    pub(in crate::shell) fn paste(&mut self, cx: &mut Context<Self>) {
        let Some(item) = cx.read_from_clipboard() else { return };
        for entry in item.entries() {
            match entry {
                ClipboardEntry::ExternalPaths(paths) => {
                    self.import(paths.paths().to_vec(), None, cx);
                    return;
                }
                ClipboardEntry::Image(image) => {
                    let Some(mut draft) = self.book.draft().cloned() else { return };
                    if self.locked_draft(&draft.id) {
                        return;
                    }
                    let Some(account) = self.account.clone() else { return };
                    let bytes = image.bytes().to_vec();
                    self.sync.waiting_first = false;
                    self.start(format!("import-{}", draft.id), async move {
                        spawn_blocking(move || {
                            let filename = account.image_file(&draft.id)?;
                            let picture = ::image::load_from_memory(&bytes)
                                .map_err(|_| ApiError::Input("剪贴板图片无法读取".into()))?;
                            picture
                                .save(&filename)
                                .map_err(|_| ApiError::Input("无法保存粘贴的图片".into()))?;
                            let errors = draft.import_pasted(filename.clone());
                            if !errors.is_empty() {
                                let _ = std::fs::remove_file(filename);
                            }
                            Ok(Msg::Work(Change::Sources(Box::new(draft), errors, None)))
                        })
                        .await?
                    });
                    cx.notify();
                    return;
                }
                _ => {}
            }
        }
        self.feedback("请先复制一张商品图", true);
        cx.notify();
    }

    pub(super) fn sources_done(
        &mut self,
        d: Draft,
        errors: Vec<String>,
        index: Option<usize>,
        cx: &mut Context<Self>,
    ) {
        let id = d.id;
        let Some(current) = self.book.drafts.get_mut(&id) else { return };
        if errors.is_empty() {
            self.project_errors.remove(&id);
        } else {
            self.project_errors.insert(id.clone(), errors.join("  ·  "));
            if current.sources.len() == d.sources.len() {
                cx.notify();
                return;
            }
        }
        current.sources = d.sources;
        if current.project_id.is_some() && d.project_id.is_none() {
            current.project_id = None;
            current.reanalyze_count = 0;
            current.brief = None;
        }
        let i = index.unwrap_or_else(|| current.sources.len().saturating_sub(1));
        let saved = current.clone();
        self.save(saved);
        let view = self.book.ensure_view(&id);
        view.selected_source = i;
        let view = view.clone();
        self.save(view);
        self.images.retry();

        if self.book.selected == id {
            self.source_options = false;
            self.film_scroll.scroll_to_item(i);
        }
        cx.notify();
    }
}
