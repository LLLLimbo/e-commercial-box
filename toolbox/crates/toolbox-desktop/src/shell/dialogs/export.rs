use super::*;
use toolbox_core::models::ExportFormat;

impl Desk {
    pub(in crate::shell) fn choose_directory(
        &mut self,
        export: bool,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let epoch = self.epoch;
        let prompt = if export { "选择导出目录" } else { "选择新的图片缓存目录" };
        let rx = cx.prompt_for_paths(PathPromptOptions {
            files: false,
            directories: true,
            multiple: false,
            prompt: Some(prompt.into()),
        });
        cx.spawn_in(w, async move |this, cx| {
            if let Ok(Ok(Some(mut paths))) = rx.await
                && let Some(path) = paths.pop()
            {
                let _ = this.update_in(cx, |s, _, cx| {
                    if s.epoch != epoch {
                        return;
                    }
                    if export {
                        if let Some(job) = s.delivery.as_mut() {
                            job.directory = path;
                        }
                    } else {
                        s.cache_op(Some(path.join("ozon-assets")), None);
                    }
                    cx.notify();
                });
            }
        })
        .detach();
    }

    fn export_plan(&self, p: &Project, only: Option<&str>) -> Delivery {
        if self.local_only() {
            Delivery::cached(p, only, &self.book.cached)
        } else {
            Delivery::new(p, only, &self.book.cached, chrono::Utc::now())
        }
    }

    pub(in crate::shell) fn export_dialog(&mut self, w: &mut Window, cx: &mut Context<Self>) {
        let Some(p) = self.book.project() else { return };
        let job = self.export_plan(p, None);
        if job.items.is_empty() {
            self.feedback("暂无可导出的成图。", true);
            cx.notify();
            return;
        }
        self.delivery = Some(job);
        self.modal = Some(Dialog::Export);
        self.notice.clear();
        self.root.focus(w, cx);
        cx.notify();
    }

    fn scope(&mut self, only: bool, cx: &mut Context<Self>) {
        let Some(p) = self.book.project() else { return };
        let section = only.then(|| self.book.view().section_id.as_str());
        let mut job = self.export_plan(p, section);
        if let Some(prev) = &self.delivery {
            job.directory = prev.directory.clone();
            job.format = prev.format;
        }
        self.delivery = Some(job);
        cx.notify();
    }

    fn version_list(&self, job: &Delivery) -> Stateful<Div> {
        let c = self.c;
        row()
            .w_full()
            .flex_wrap()
            .gap_y(px(3.))
            .id("active-versions")
            .max_h(px(122.))
            .overflow_y_scroll()
            .children(job.versions.iter().map(|v| c.hint(v.clone()).w(px(70.)).whitespace_nowrap()))
    }

    pub(super) fn export_view(&self, cx: &Context<Self>) -> Div {
        let c = self.c;
        let job = self.delivery.as_ref().unwrap();
        let n = job.items.len();
        let (scope, format) = self.delivery_options(job, cx);
        let mut body = col()
            .gap(px(13.))
            .child(c.title("导出商品图片"))
            .child(scope)
            .child(format)
            .child(c.line())
            .child(text(format!("导出生效版本，共 {n} 张"), 14., c.text).font_weight(FontWeight::SEMIBOLD))
            .child(self.version_list(job));
        if !job.missing.is_empty() {
            body = body.child(
                text(format!("跳过未完成或缺失的图片  {}", job.missing.join("、")), 12., c.warn)
                    .id("missing")
                    .max_h(px(74.))
                    .overflow_y_scroll(),
            );
        }
        let bad = job.items.iter().filter(|i| i.ratio_valid == Some(false)).count();
        if bad > 0 {
            body = body.child(text(format!("{bad} 张图片比例需核对，将保留原图尺寸。"), 12., c.warn));
        }
        body = body
            .child(row().child(c.hint("保存位置 · 同名时另存副本")).child(space()).child(self.button(
                "path",
                "更换目录",
                Tone::Quiet,
                cx,
                |s, w, cx| s.choose_directory(true, w, cx),
            )))
            .child(
                text(job.target().display().to_string(), 13., c.text).bg(c.soft).p(px(10.)).rounded(px(9.)),
            );
        let busy = self.busy.contains("export");
        let label = if busy { "正在导出…".into() } else { format!("导出 {n} 张") };
        body.child(
            row()
                .justify_end()
                .gap(px(10.))
                .child(self.button("cancel-dialog", "返回", Tone::Secondary, cx, |s, _, cx| s.dismiss(cx)))
                .child(self.button(
                    "save",
                    label,
                    if busy || n == 0 { Tone::Off } else { Tone::Primary },
                    cx,
                    |s, _, cx| s.export(cx),
                )),
        )
    }

    fn export(&mut self, cx: &mut Context<Self>) {
        let Some(job) = self.delivery.clone() else { return };
        let api = self.api.clone().unwrap();
        let cache = self.storage.as_ref().unwrap().cache.clone();
        let user = self.account.as_ref().unwrap().user.clone();
        self.notice.clear();
        self.start("export", async move {
            let r = job.export(api, &user, cache).await?;
            Ok(Msg::Panel(panels::Change::Export(r.output_path.into(), r.exported_count)))
        });
        cx.notify();
    }
    pub(super) fn exported(&self, n: usize, cx: &Context<Self>) -> Div {
        let c = self.c;
        let path = self.panels.last_export.clone().unwrap_or_default();
        col()
            .gap(px(16.))
            .child(c.title(format!("已导出 {n} 张图片")))
            .child(c.hint(path.display().to_string()))
            .child(
                row()
                    .justify_end()
                    .gap(px(8.))
                    .child(self.button("close-export", "完成", Tone::Secondary, cx, |s, _, cx| s.dismiss(cx)))
                    .child(self.button(
                        "show-export",
                        "打开所在目录",
                        Tone::Primary,
                        cx,
                        move |s, _, cx| {
                            if let Some(dir) = path.parent() {
                                let _ = open::that_detached(dir);
                            }
                            s.dismiss(cx)
                        },
                    )),
            )
    }

    fn delivery_options(&self, job: &Delivery, cx: &Context<Self>) -> (Div, Div) {
        let c = self.c;
        let mut scope = row().gap(px(7.)).child(text("图片范围", 13., c.sub)).child(space());
        for (label, only) in [("整套成图", false), ("当前图片", true)] {
            scope = scope.child(self.button(
                label,
                label,
                if job.only.is_some() == only { Tone::Selected } else { Tone::Secondary },
                cx,
                move |s, _, cx| s.scope(only, cx),
            ));
        }
        let mut format = row().gap(px(7.)).child(text("导出格式", 13., c.sub)).child(space());
        for (label, f) in [("文件夹", ExportFormat::Folder), ("ZIP", ExportFormat::Zip)] {
            format = format.child(self.button(
                label,
                label,
                if job.format == f { Tone::Selected } else { Tone::Secondary },
                cx,
                move |s, _, cx| {
                    if let Some(j) = s.delivery.as_mut() {
                        j.format = f;
                    }
                    cx.notify()
                },
            ));
        }
        (scope, format)
    }
}
