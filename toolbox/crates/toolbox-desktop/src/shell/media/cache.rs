use super::*;
use std::sync::atomic::{AtomicBool, Ordering};
use tokio::sync::{Notify, OwnedSemaphorePermit, Semaphore};

/// The canvas can promote a queued file without starting a second download.
#[derive(Default)]
pub(super) struct Request {
    visible: AtomicBool,
    focus: Notify,
    display: Notify,
}

impl Request {
    pub(super) fn visible(&self) -> bool {
        self.visible.load(Ordering::Acquire)
    }
}

pub(super) struct Slots {
    background: Arc<Semaphore>,
    canvas: Arc<Semaphore>,
    thumbnails: Arc<Semaphore>,
}

impl Slots {
    pub(super) async fn acquire(&self, request: &Request) -> Option<OwnedSemaphorePermit> {
        tokio::select! {
            biased;
            _ = request.focus.notified() => self.canvas.clone().acquire_owned().await.ok(),
            permit = async {
                request.display.notified().await;
                self.thumbnails.clone().acquire_owned().await
            } => permit.ok(),
            permit = self.background.clone().acquire_owned() => permit.ok(),
        }
    }

    fn close(&self) {
        self.background.close();
        self.canvas.close();
        self.thumbnails.close();
    }
}

#[derive(Clone, Hash, PartialEq, Eq, Debug)]
pub struct Key {
    pub(super) id: String,
    pub(super) side: u32,
}

struct Item {
    image: Arc<RenderImage>,
    used: u64,
    bytes: usize,
}
pub struct Images {
    items: HashMap<Key, Item>,
    pub(super) loading: HashMap<String, Arc<Request>>,
    pub(super) errors: HashMap<String, String>,
    counter: u64,
    pub(super) slots: Arc<Slots>,
}

impl Default for Images {
    fn default() -> Self {
        Self {
            items: HashMap::new(),
            loading: HashMap::new(),
            errors: HashMap::new(),
            counter: 0,
            slots: Arc::new(Slots {
                background: Arc::new(Semaphore::new(3)),
                canvas: Arc::new(Semaphore::new(2)),
                thumbnails: Arc::new(Semaphore::new(2)),
            }),
        }
    }
}
impl Images {
    pub(super) fn request(&mut self, id: &str, visible: bool, priority: bool) -> Option<Arc<Request>> {
        let new = !self.loading.contains_key(id);
        let request = self.loading.entry(id.to_owned()).or_default();
        if visible && !request.visible.swap(true, Ordering::AcqRel) {
            request.display.notify_one();
        }
        if priority {
            request.focus.notify_one();
        }
        new.then(|| request.clone())
    }

    pub fn clear(&mut self, w: &mut Window, cx: &mut App) {
        self.slots.close();
        for (_, item) in self.items.drain() {
            cx.drop_image(item.image, Some(w));
        }
        *self = Self::default();
    }
    pub fn retry(&mut self) {
        self.errors.clear()
    }
    pub fn failed(&self, id: &str) -> bool {
        self.errors.contains_key(id)
    }
    pub(super) fn get(&mut self, key: &Key) -> Option<Arc<RenderImage>> {
        let item = self.items.get_mut(key)?;
        self.counter += 1;
        item.used = self.counter;
        Some(item.image.clone())
    }
    pub(super) fn insert(&mut self, key: Key, image: Arc<RenderImage>, w: &mut Window, cx: &mut App) {
        self.counter += 1;
        let bytes = image.as_bytes(0).map_or(0, |d| d.len());
        if let Some(old) = self.items.insert(key, Item { image, used: self.counter, bytes }) {
            cx.drop_image(old.image, Some(w));
        }
        while let Some(large) = self.over_budget() {
            let oldest = self
                .items
                .iter()
                .filter(|(k, _)| (k.side > super::THUMB) == large)
                .min_by_key(|(_, i)| i.used)
                .map(|(k, _)| k.clone())
                .unwrap();
            if let Some(item) = self.items.remove(&oldest) {
                cx.drop_image(item.image, Some(w));
            }
        }
    }
    // Reserve room for both sides of a comparison while bounding thumbnail retention.
    fn over_budget(&self) -> Option<bool> {
        let (mut count, mut large, mut small) = (0, 0, 0);
        for (k, image) in &self.items {
            if k.side > super::THUMB {
                count += 1;
                large += image.bytes;
            } else {
                small += image.bytes;
            }
        }
        if count > 2 || (count > 1 && large > 144 * 1024 * 1024) {
            Some(true)
        } else if small > 48 * 1024 * 1024 {
            Some(false)
        } else {
            None
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::time::Duration;

    #[tokio::test]
    async fn preview_jumps_the_prefetch_queue_without_duplicate_work() {
        let mut images = Images::default();
        let slots = images.slots.clone();
        let _held = slots.background.clone().acquire_many_owned(3).await.unwrap();
        let request = images.request("p30", false, false).unwrap();
        assert!(!request.visible());
        let job = tokio::spawn(async move { slots.acquire(&request).await });
        tokio::task::yield_now().await;
        assert!(!job.is_finished());
        assert!(images.request("p30", true, true).is_none());
        assert!(images.loading["p30"].visible());
        let permit = tokio::time::timeout(Duration::from_secs(1), job).await.unwrap().unwrap();
        assert!(permit.is_some());
        assert_eq!(images.loading.len(), 1);
    }

    #[tokio::test]
    async fn visible_thumbs_pass_background_work_and_leave_the_canvas_free() {
        let mut images = Images::default();
        let slots = images.slots.clone();
        let _held = slots.background.clone().acquire_many_owned(3).await.unwrap();
        let request = images.request("p29", false, false).unwrap();
        assert!(images.request("p29", true, false).is_none());
        let permit = tokio::time::timeout(Duration::from_millis(500), slots.acquire(&request)).await.unwrap();
        assert!(permit.is_some());
        assert_eq!(slots.canvas.available_permits(), 2);
    }

    #[tokio::test]
    async fn clearing_queue_drops_old_prefetch_work_even_if_all_slots_are_busy() {
        let mut images = Images::default();
        let slots = images.slots.clone();
        let _held = slots.background.clone().acquire_many_owned(3).await.unwrap();
        let request = images.request("file", false, false).unwrap();
        slots.close();
        assert!(slots.acquire(&request).await.is_none());
    }
}
