use super::*;
use tokio::sync::Semaphore;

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
    pub(super) loading: HashSet<String>,
    pub(super) errors: HashMap<String, String>,
    counter: u64,
    pub(super) slots: Arc<Semaphore>,
}

impl Default for Images {
    fn default() -> Self {
        Self {
            items: HashMap::new(),
            loading: HashSet::new(),
            errors: HashMap::new(),
            counter: 0,
            slots: Arc::new(Semaphore::new(3)),
        }
    }
}
impl Images {
    pub fn clear(&mut self, w: &mut Window, cx: &mut App) {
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
        self.items.insert(key, Item { image, used: self.counter, bytes });
        while self.items.len() > 1
            && (self.items.values().map(|i| i.bytes).sum::<usize>() > 192 * 1024 * 1024
                || self.items.keys().filter(|k| k.side > 430).count() > 2)
        {
            let large = self.items.keys().filter(|k| k.side > 430).count() > 2;
            let oldest = self
                .items
                .iter()
                .filter(|(k, _)| !large || k.side > 430)
                .min_by_key(|(_, i)| i.used)
                .map(|(k, _)| k.clone())
                .unwrap();
            if let Some(item) = self.items.remove(&oldest) {
                cx.drop_image(item.image, Some(w));
            }
        }
    }
}
