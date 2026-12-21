use super::*;

pub(in crate::shell) struct DialogFocus {
    pub(super) container: FocusHandle,
    previous: Option<WeakFocusHandle>,
}

impl DialogFocus {
    pub(in crate::shell) fn new(cx: &App) -> Self {
        Self { container: cx.focus_handle(), previous: None }
    }

    pub(in crate::shell) fn sync(&mut self, open: bool, root: &FocusHandle, w: &mut Window, cx: &mut App) {
        if open {
            if !self.container.contains_focused(w, cx) {
                self.previous.get_or_insert_with(|| w.focused(cx).as_ref().unwrap_or(root).downgrade());
                self.container.focus(w, cx);
            }
        } else if let Some(previous) = self.previous.take()
            && self.container.contains_focused(w, cx)
        {
            previous.upgrade().as_ref().unwrap_or(root).focus(w, cx);
        }
    }
}
