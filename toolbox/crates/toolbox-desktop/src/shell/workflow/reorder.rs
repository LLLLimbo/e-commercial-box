use super::*;
use tokio::task::spawn_blocking;
use toolbox_core::project::Role as ReferenceRole;

impl Desk {
    pub(in crate::shell) fn alter_source(&mut self, index: usize, remove: bool, cx: &mut Context<Self>) {
        let Some(mut draft) = self.book.draft().cloned() else { return };
        if self.locked_draft(&draft.id) || index >= draft.sources.len() {
            return;
        }
        let detach = if remove { draft.sources.remove(index).uploaded() } else { true };
        if remove && let Some(first) = draft.sources.first_mut() {
            first.reference.set_role(ReferenceRole::SameProduct);
        }
        if !detach {
            self.sources_done(draft, vec![], Some(0), cx);
            return;
        }
        let project = draft.project_id.as_ref().and_then(|id| self.book.projects.get(id)).cloned();
        let (Some(api), Some(account), Some(storage)) =
            (self.api.clone(), self.account.clone(), self.storage.clone())
        else {
            return;
        };
        self.start(format!("import-{}", draft.id), async move {
            let changed =
                prepare_local_copy(&mut draft, project, api, account, storage).await.and_then(|_| {
                    if remove { draft.detach() } else { draft.make_main(index) }.map_err(ApiError::Input)
                });
            Ok(Msg::Work(match changed {
                Ok(()) => Change::Sources(Box::new(draft), vec![], Some(0)),
                Err(e) => Change::Failed(draft.id, e),
            }))
        });
        cx.notify();
    }
}

async fn prepare_local_copy(
    draft: &mut Draft,
    project: Option<Project>,
    api: Arc<Api>,
    account: Account,
    storage: Storage,
) -> api::Result<()> {
    for source in &mut draft.sources {
        if !source.uploaded() {
            continue;
        }
        if let Some(path) = &source.path
            && tokio::fs::try_exists(path).await?
        {
            continue;
        }
        let p = project.as_ref().ok_or_else(|| ApiError::Input("请先同步这件商品。".into()))?;
        let photo = Photo::asset(p, &source.reference.asset_id);
        let path = photo.fetch(api.clone(), storage.clone(), account.user.clone(), false).await?;
        let id = draft.id.clone();
        let account = account.clone();
        let previous = source.clone();
        *source = spawn_blocking(move || account.copy_source(&id, &previous, &path)).await??;
    }
    Ok(())
}
