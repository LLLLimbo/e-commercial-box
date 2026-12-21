mod cache;
mod source;
use super::*;
pub(super) use cache::Images;
use cache::{Key, Request};
use chrono::Utc;
pub use source::Photo;
use source::{decode, qr};
use tokio::task::spawn_blocking;

const THUMB: u32 = 430;

pub(super) struct Loaded {
    key: Key,
    request: Arc<Request>,
    result: api::Result<Option<Arc<RenderImage>>>,
}

impl Desk {
    pub(super) fn image_ready(
        &mut self,
        Loaded { key, request, result }: Loaded,
        w: &mut Window,
        cx: &mut Context<Self>,
    ) {
        let Some(active) = self.images.loading.get(&key.id) else { return };
        if !Arc::ptr_eq(active, &request) {
            return;
        }
        self.images.loading.remove(&key.id);
        match result {
            Ok(image) => {
                if !key.id.contains(':') {
                    self.book.cached.insert(key.id.clone());
                }
                if let Some(image) = image {
                    self.images.insert(key, image, w, cx);
                }
            }
            Err(e) if e.gate() => self.handle_gate(e, w, cx),
            Err(e) => {
                self.book.cached.remove(&key.id);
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
        let small = Key { id: id.clone(), side: THUMB };
        let preview = self.images.get(&small);
        let priority = side > THUMB || matches!(photo, Photo::Support(..));
        let key = if preview.is_none() && side > THUMB && !matches!(photo, Photo::Support(..)) {
            small
        } else {
            key
        };
        self.enqueue(photo, key, true, priority);
        preview
    }

    fn enqueue(&mut self, photo: Photo, key: Key, visible: bool, priority: bool) {
        let (Some(account), Some(api), Some(storage)) =
            (&self.account, self.api.clone(), self.storage.clone())
        else {
            return;
        };
        if self.local_only() && matches!(photo, Photo::Cloud { .. }) && !self.book.cached.contains(&key.id) {
            self.images.errors.insert(key.id, "本机没有副本".into());
            return;
        }
        if self.images.failed(&key.id) {
            return;
        }
        let Some(request) = self.images.request(&key.id, visible, priority) else { return };
        let slots = self.images.slots.clone();
        let user = account.user.clone();
        self.start("", async move {
            let Some(_slot) = slots.acquire(&request).await else { return Ok(Msg::Saved) };
            let result = match &photo {
                Photo::Support(_, url) => qr(url).await.map(Some),
                _ => match photo.fetch(api, storage, user, key.side <= THUMB).await {
                    Ok(path) if request.visible() => {
                        let side = key.side;
                        spawn_blocking(move || decode(path, side))
                            .await
                            .unwrap_or_else(|e| Err(e.into()))
                            .map(Some)
                    }
                    Ok(_) => Ok(None),
                    Err(e) => Err(e),
                },
            };
            Ok(Msg::Image(Loaded { key, request, result }))
        });
    }

    pub(super) fn thumb(&mut self, photo: Option<Photo>, width: f32, height: f32) -> Div {
        let c = self.c;
        let item = photo.and_then(|p| self.load_photo(p, THUMB));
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
        if self.local_only() || !p.writable(Utc::now()) {
            return;
        }
        for a in p.sections.iter().filter_map(|s| s.active()) {
            if !self.book.cached.contains(&a.id) {
                let key = Key { id: a.id.clone(), side: THUMB };
                self.enqueue(Photo::asset(p, &a.id), key, false, false);
            }
        }
    }
}
