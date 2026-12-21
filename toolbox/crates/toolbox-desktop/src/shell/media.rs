mod cache;
mod source;
use super::*;
pub use cache::{Images, Key};
use chrono::Utc;
pub use source::Photo;
use source::{decode, qr};
use tokio::task::spawn_blocking;

impl Desk {
    pub(super) fn image_ready(
        &mut self,
        key: Key,
        result: api::Result<Arc<RenderImage>>,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) {
        self.images.loading.remove(&key.id);
        match result {
            Ok(image) => {
                if !key.id.contains(':') {
                    self.book.cached.insert(key.id.clone());
                }
                self.images.insert(key, image, w, cx);
            }
            Err(e) if e.gate() => self.handle_gate(e, w, cx),
            Err(e) => {
                self.images.errors.insert(key.id, e.to_string());
            }
        }
    }

    pub(super) fn load_photo(&mut self, photo: Photo, side: u32) -> Option<Arc<RenderImage>> {
        let id = photo.id();
        let key = Key { id: id.clone(), side };
        if let Some(image) = self.images.get(&key) {
            return Some(image);
        }
        let small = Key { id: id.clone(), side: 430 };
        let preview = self.images.get(&small);
        if self.images.failed(&id) || !self.images.loading.insert(id) {
            return preview;
        }
        let key =
            if preview.is_none() && side > 430 && !matches!(photo, Photo::Support(..)) { small } else { key };
        let slots = self.images.slots.clone();
        let user = self.account.as_ref()?.user.clone();
        let api = self.api.clone()?;
        let storage = self.storage.clone()?;
        self.start("", async move {
            let _slot = slots.acquire().await.unwrap();
            let result = match &photo {
                Photo::Support(_, url) => qr(url).await,
                _ => match photo.fetch(api, storage, user, key.side <= 430).await {
                    Ok(path) => {
                        let side = key.side;
                        spawn_blocking(move || decode(path, side)).await?
                    }
                    Err(e) => Err(e),
                },
            };
            Ok(Msg::Image(key, result))
        });
        preview
    }

    pub(super) fn thumb(&mut self, photo: Option<Photo>, width: f32, height: f32) -> Div {
        let c = self.c;
        let item = photo.and_then(|p| self.load_photo(p, 430));
        let slot = row()
            .w(px(width))
            .h(px(height))
            .flex_shrink_0()
            .justify_center()
            .rounded(px(8.))
            .bg(c.canvas)
            .overflow_hidden();
        if let Some(item) = item {
            slot.child(img(item).size_full().object_fit(ObjectFit::Cover).rounded(px(8.)))
        } else {
            slot.child(icon(Icon::Image, 16., c.sub))
        }
    }

    pub(super) fn prefetch(&mut self, p: &Project) {
        if !p.writable(Utc::now()) {
            return;
        }
        for a in p.sections.iter().filter_map(|s| s.active()) {
            if !self.book.cached.contains(&a.id) {
                self.load_photo(Photo::asset(p, &a.id), 430);
            }
        }
    }
}
