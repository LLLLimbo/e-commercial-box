use crate::book::{Book, Filter, Layout};
use chrono::{Duration, Utc};
use serde_json::json;
use toolbox_core::{
    local::Workspace,
    project::{Draft, Project},
    run::Run,
};

fn project(id: &str) -> Project {
    serde_json::from_value(json!({"name":format!("商品 {id}"),"id":id,"heroCount":2,
        "expiresAt":Utc::now()+Duration::hours(30),"updatedAt":"2026-10-02T01:00:00Z",
        "sections":[{"id":"s","kind":"HERO","orderIndex":0,"versions":[{"id":"v1"},{"id":"v2"}],"currentAssetId":"v2"},
        {"id":"t","orderIndex":1,"kind":"HERO"}]})).unwrap()
}

#[test]
fn switching_preserves_per_product_state_and_out_of_order_results_do_not_take_focus() {
    let mut b = Book::default();
    b.receive(project("a"));
    b.receive(project("b"));
    b.select("a");
    b.step(1);
    b.zoom(0.5);
    b.select("b");
    b.view_mut().edits.insert("s".into(), "蓝色".into());
    b.receive(project("a"));
    assert_eq!(b.selected, "b");
    b.select("a");
    assert_eq!(b.view().section_id, "t");
    assert_eq!(b.view().zoom, 1.5);
    b.select("b");
    assert_eq!(b.view().edits["s"], "蓝色");
    assert_eq!(b.view().zoom, 1.);
}

#[test]
fn filtering_and_resume_keep_only_one_row_per_cloud_draft() {
    let p = project("a");
    let draft = Draft { project_id: Some("a".into()), ..Draft::default() };
    let mut b = Book::restore(Workspace {
        projects: vec![p, project("b")],
        drafts: vec![draft.clone()],
        selected: draft.id.clone(),
        ..Default::default()
    });
    assert_eq!(b.rows(Filter::All, "").len(), 2);
    assert_eq!(b.rows(Filter::All, "商品 b").len(), 1);
    assert_eq!(b.rows(Filter::Expiring, "").len(), 1);
    let r: Run = serde_json::from_value(json!({"id":"run","runType":"create","projectId":"b",
        "status":"WAITING_INPUT","updatedAt":"2026-10-01T00:00:00Z"}))
    .unwrap();
    b.runs.apply(r);
    assert_eq!(b.rows(Filter::Todo, ""), vec!["b"]);
    assert_eq!(b.selected, draft.id);
    assert!(b.rows(Filter::Local, "").is_empty());
    assert!(matches!(b.layout, Layout::Single));
}

#[test]
fn stale_details_cannot_change_active_version_after_refresh() {
    let mut b = Book::default();
    let mut p = project("p");
    b.receive(p.clone());
    b.select("p");
    p.updated_at -= Duration::seconds(5);
    p.sections[0].current_asset_id = Some("v1".into());
    b.receive(p);
    assert_eq!(b.section().unwrap().active().unwrap().id, "v2");
}

#[test]
fn restart_rebuilds_waiting_editor_without_overwriting_local_copy() {
    let mut waiting: Run = serde_json::from_value(json!({
        "id":"active","projectId":"a","runType":"create","status":"WAITING_PROMPTS",
        "updatedAt":"2026-11-12T00:00:00Z","sections":[
          {"id":"s","editableCopy":"Наушники"},
          {"id":"t","editableCopy":"Батарея"}
        ]
    }))
    .unwrap();
    let mut restored = Book::restore(Workspace {
        projects: vec![project("a")],
        runs: vec![waiting.clone()],
        ..Default::default()
    });
    assert_eq!(restored.view().copy.len(), 2);
    assert_eq!(restored.view().section_id, "s");
    restored.view_mut().copy[0].editable_copy = "Моя правка".into();
    restored.pick(1);
    restored.view_mut().copy.pop();
    let views = std::collections::BTreeMap::from([("a".into(), restored.view().clone())]);
    waiting.sections[0].editable_copy = "Сервер".into();
    let restored = Book::restore(Workspace {
        projects: vec![project("a")],
        runs: vec![waiting],
        views,
        ..Default::default()
    });
    assert_eq!(restored.view().copy[0].editable_copy, "Моя правка");
    assert_eq!(restored.view().copy[1].editable_copy, "Батарея");
    assert_eq!(restored.view().section_id, "t");
}

#[test]
fn unresolved_receipts_only_block_the_original_product_or_section() {
    use toolbox_core::{local::Pending, run::EditMode};
    let mut book = Book::default();
    let draft = Pending::new("cloud", None, Some("draft"));
    let mut edit = Pending::new("another", Some("s"), None);
    edit.edit = Some((EditMode::Repaint, "将背景改为暖色".into()));
    book.pending = vec![draft.clone(), edit.clone()];
    assert_eq!(book.unresolved("draft", None).unwrap().key, draft.key);
    assert!(book.unresolved("another", Some("t")).is_none());
    assert!(book.unresolved("different", Some("s")).is_none());
    assert_eq!(book.unresolved("another", Some("s")).unwrap().edit, edit.edit);
}
