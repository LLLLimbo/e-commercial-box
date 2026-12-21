use super::{Api, ApiError, Result};
use crate::project::{Asset, Draft, Project, Source};
use reqwest::{
    Body, Method, Url,
    header::{CONTENT_LENGTH, HeaderName, HeaderValue},
};
use serde::Deserialize;
use serde_json::json;
use std::{collections::HashMap, time::Duration};
use tokio::fs::File;
use tokio_util::io::ReaderStream;

#[derive(Deserialize)]
#[serde(rename_all = "camelCase")]
struct Ticket {
    asset_id: String,
    object_key: String,
    upload_url: String,
    headers: Option<HashMap<String, String>>,
}

impl Api {
    // The checkpoint contains only confirmed asset IDs. Reopening the draft skips those uploads.
    pub async fn prepare(
        &self,
        draft: &mut Draft,
        checkpoint: impl Fn(&Draft) -> Result<()>,
    ) -> Result<Project> {
        draft.validate().map_err(ApiError::Input)?;
        for s in draft.sources.iter().filter(|s| !s.uploaded()) {
            let path = s.path.as_ref().ok_or_else(|| ApiError::Input(format!("请重新定位 {}", s.name)))?;
            if !tokio::fs::try_exists(path).await? {
                return Err(ApiError::Input(format!("找不到 {}，请重新定位", s.name)));
            }
        }
        let id = match &draft.project_id {
            Some(id) => id.clone(),
            None => {
                let project: Project = self.post("/projects", draft.payload(false), None).await?;
                if project.id.is_empty() {
                    return Err(ApiError::InvalidData);
                }
                draft.project_id = Some(project.id.clone());
                checkpoint(draft)?;
                project.id
            }
        };
        for index in 0..draft.sources.len() {
            let source = &draft.sources[index];
            if source.uploaded() {
                continue;
            }
            let asset = self.upload(&id, index, source).await?;
            draft.sources[index].reference.asset_id = asset.id;
            checkpoint(draft)?;
        }
        self.write(Method::PATCH, &format!("/projects/{id}"), draft.payload(true), None).await
    }

    async fn upload(&self, id: &str, index: usize, source: &Source) -> Result<Asset> {
        let path = source.path.as_ref().ok_or(ApiError::InvalidData)?;
        let file = File::open(path)
            .await
            .map_err(|_| ApiError::Input(format!("无法读取 {}，请重新定位", source.name)))?;
        if file.metadata().await?.len() != source.bytes {
            return Err(ApiError::Input(format!("{} 已改变，请重新选择", source.name)));
        }
        let mut body = json!({"fileName":source.name,"mimeType":source.mime,"fileSize":source.bytes,
            "kind":if index==0{"source_main"}else{"source_ref"},"sortOrder":index});
        let ticket: Ticket =
            self.post(&format!("/projects/{id}/assets/presign-upload"), body.clone(), None).await?;
        self.put_storage(&ticket, file, source.bytes).await?;
        body["assetId"] = json!(ticket.asset_id);
        body["objectKey"] = json!(ticket.object_key);
        body.as_object_mut().unwrap().remove("fileSize");
        let asset: Asset = self.post(&format!("/projects/{id}/assets/confirm"), body, None).await?;
        if asset.id != ticket.asset_id {
            return Err(ApiError::InvalidData);
        }
        Ok(asset)
    }

    async fn put_storage(&self, ticket: &Ticket, file: File, size: u64) -> Result<()> {
        self.check()?;
        let url = Url::parse(&ticket.upload_url).map_err(|_| ApiError::InvalidData)?;
        if url.scheme() != "https" && !(cfg!(debug_assertions) && url.scheme() == "http") {
            return Err(ApiError::InvalidData);
        }
        let mut req = self.client.put(url).timeout(Duration::from_secs(180)).header(CONTENT_LENGTH, size);
        for (name, val) in ticket.headers.iter().flatten() {
            let name = HeaderName::try_from(name).map_err(|_| ApiError::InvalidData)?;
            if name == CONTENT_LENGTH {
                continue;
            }
            let val = HeaderValue::try_from(val).map_err(|_| ApiError::InvalidData)?;
            req = req.header(name, val);
        }
        let res = req.body(Body::wrap_stream(ReaderStream::new(file))).send().await?;
        if !res.status().is_success() {
            return Err(ApiError::Input("图片上传失败，请检查网络并重试".into()));
        }
        Ok(())
    }
}
