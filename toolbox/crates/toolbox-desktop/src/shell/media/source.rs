use super::*;
use ::image::{DynamicImage, Frame, ImageDecoder, ImageReader, imageops::FilterType};
use chrono::{DateTime, Utc};
use tokio::task::spawn_blocking;
use toolbox_core::{
    models::{CacheResolveResult, CacheStoreRequest},
    project::Source,
};

#[derive(Debug, Clone)]
pub enum Photo {
    Disk(PathBuf),
    Cloud { project: String, id: String, expires: DateTime<Utc>, mime: Option<String> },
    Support(String, String),
}
impl Photo {
    pub fn asset(p: &Project, id: &str) -> Self {
        let a = p.asset(id);
        let expiry = a.map(|a| a.expires_at).filter(|t| t.timestamp() > 0).unwrap_or(p.expires_at);
        Self::Cloud {
            project: p.id.clone(),
            id: id.into(),
            expires: if p.is_readonly { DateTime::UNIX_EPOCH } else { p.expires_at.min(expiry) },
            mime: a.map(|a| a.mime_type.clone()),
        }
    }
    pub fn source(s: &Source, p: Option<&Project>) -> Option<Self> {
        if let Some(path) = &s.path {
            return Some(Self::Disk(path.clone()));
        }
        Some(Self::asset(p?, &s.reference.asset_id))
    }
    pub fn id(&self) -> String {
        match self {
            Photo::Disk(p) => format!("file:{}", p.display()),
            Photo::Cloud { id, .. } => id.clone(),
            Photo::Support(id, _) => format!("qr:{id}"),
        }
    }

    pub(in crate::shell) async fn fetch(
        &self,
        api: Arc<Api>,
        storage: Storage,
        user: String,
        thumb: bool,
    ) -> api::Result<PathBuf> {
        match self {
            Self::Disk(path) => Ok(path.clone()),
            Self::Cloud { id, project, expires, mime } => {
                let cache = storage.cache.clone();
                let (u, a) = (user.clone(), id.clone());
                let hit = spawn_blocking(move || cache.resolve_asset(&u, &a)).await??;
                let found = match hit {
                    CacheResolveResult::Hit { asset } if asset.project_id == *project => *asset,
                    CacheResolveResult::Hit { .. } => return Err(ApiError::InvalidData),
                    _ => {
                        if *expires <= Utc::now() {
                            return Err(ApiError::Input("本机没有这张图的副本".into()));
                        }
                        let url = api.download_url(id).await?;
                        storage
                            .cache
                            .store_from_url(CacheStoreRequest {
                                user_id: user,
                                project_id: project.clone(),
                                asset_id: id.clone(),
                                url,
                                expected_sha256: None,
                                mime_type: mime.clone(),
                                cloud_expires_at: expires.timestamp(),
                            })
                            .await?
                    }
                };
                if thumb && tokio::fs::try_exists(&found.thumb_abs_path).await? {
                    Ok(found.thumb_abs_path.into())
                } else {
                    Ok(found.local_abs_path.into())
                }
            }
            Self::Support(_, _) => Err(ApiError::InvalidData),
        }
    }
}

pub(super) fn decode(path: PathBuf, side: u32) -> api::Result<Arc<RenderImage>> {
    let reader = ImageReader::open(path)?.with_guessed_format()?;
    let mut decoder = reader.into_decoder().map_err(|_| ApiError::InvalidData)?;
    let orientation = decoder.orientation().map_err(|_| ApiError::InvalidData)?;
    let mut image = DynamicImage::from_decoder(decoder).map_err(|_| ApiError::InvalidData)?;
    image.apply_orientation(orientation);
    if image.width().max(image.height()) > side {
        image = image.resize(side, side, FilterType::Triangle)
    }
    Ok(render(image))
}

fn render(image: DynamicImage) -> Arc<RenderImage> {
    let mut data = image.into_rgba8();
    for px in data.as_chunks_mut::<4>().0 {
        px.swap(0, 2);
    }
    Arc::new(RenderImage::new([Frame::new(data)]))
}

pub(super) async fn qr(url: &str) -> api::Result<Arc<RenderImage>> {
    let bytes = api::support_qr(url).await?;
    spawn_blocking(move || ::image::load_from_memory(&bytes).map(render))
        .await?
        .map_err(|_| ApiError::InvalidData)
}
