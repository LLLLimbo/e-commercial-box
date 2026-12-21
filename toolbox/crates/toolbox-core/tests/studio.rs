use chrono::{DateTime, Duration, Utc};
use serde_json::{Value, json};
use toolbox_core::models::ExportImageKind;
use toolbox_core::project::{Availability, Draft, Project, Role, Sale, Source};
use toolbox_core::run::{Run, RunBook, Status};

fn now() -> DateTime<Utc> {
    "2026-12-20T04:00:00Z".parse().unwrap()
}

#[test]
fn drafts_validate_counts_composition_and_main_image_bindings() {
    let mut d = Draft::default();
    assert_eq!(d.total(), 5);
    assert!(d.validate().is_err());
    d.sources = vec![Source::remote("main"), Source::remote("second")];
    d.project_id = Some("old".into());
    d.product.specifications = "钢 35 mm".into();
    assert!(d.validate().is_ok());
    d.hero_count = 0;
    assert!(d.validate().is_err());
    d.detail_count = 21;
    assert!(d.validate().is_err());
    d.detail_count = 20;
    d.hero_count = 10;
    assert_eq!(d.cost(Some(29)).unwrap_err(), "还差 1 额度");
    assert!(d.cost(None).is_err());
    d.set_sale(Sale::Bundle);
    assert!(d.validate().is_err());
    for m in &mut d.product.composition.as_mut().unwrap().members {
        m.name = m.id.clone();
    }
    d.sources[1].reference.role = Role::BundleMember;
    assert!(d.validate().is_err());
    d.sources[1].reference.member_ids = vec![d.product.composition.as_ref().unwrap().members[0].id.clone()];
    assert!(d.validate().is_ok());
    let patch = d.payload(true);
    assert_eq!(patch["ozonProduct"]["attributes"], "钢 35 mm");
    assert_eq!(patch["ozonReferences"][0]["role"], "same_product");
    assert_eq!(patch["ozonReferences"][1]["role"], "bundle_member");
    assert!(d.make_main(1).is_err(), "uploaded-only drafts need a local source first");
    for s in &mut d.sources {
        s.path = Some("original.png".into());
    }
    d.make_main(1).unwrap();
    assert!(d.project_id.is_none());
    assert!(d.sources.iter().all(|s| s.reference.asset_id.is_empty()));
    assert_eq!(d.sources[0].reference.role, Role::SameProduct);
    assert!(d.payload(false).get("ozonReferences").is_none());
}

fn project() -> Project {
    serde_json::from_value(json!({
        "id":"p","name":"耳机","heroCount":1,"detailCount":1,"ozonProduct":{"attributes":"100 mm"},
        "ozonReferences":null, "expiresAt":now()+Duration::hours(48), "unknownPrompt":"hidden",
        "assets":null, "sections":[
           {"id":"b","kind":"DETAIL","orderIndex":1,"currentAssetId":"z","versions":[{"id":"z","versionNumber":1}]},
           {"id":"a","kind":"HERO","orderIndex":0,"currentAssetId":"y","imageRole":"catalog_main","versions":[
             {"id":"x","versionNumber":1,"isActive":true},{"id":"y","versionNumber":2}]}]
    })).unwrap()
}

#[test]
fn preview_never_changes_export_or_order_and_no_internal_fields_survive() {
    let p = project();
    let selected = p.section("a").unwrap();
    assert_eq!(selected.preview(Some("x")).unwrap().id, "x");
    let items = p.export_items(None);
    assert_eq!(items.len(), 2);
    assert_eq!(items[0].asset_id, "y");
    assert_eq!(items[0].kind, ExportImageKind::Hero);
    assert_eq!(p.export_items(Some("b"))[0].asset_id, "z");
    assert_eq!(p.product.specifications, "100 mm");
    assert!(!serde_json::to_string(&p).unwrap().contains("hidden"));
}

#[test]
fn delivery_is_local_only_after_expiry_and_can_save_as_without_overwriting() {
    use toolbox_core::{
        delivery::{Delivery, unique_target},
        models::ExportFormat,
    };
    let mut p = project();
    p.is_readonly = true;
    p.name = "../A:*?".into();
    let mut job = Delivery::new(&p, None, &["y".to_string()].into(), now());
    assert_eq!(job.items.len(), 1);
    assert_eq!(job.items[0].asset_id, "y");
    assert_eq!(job.missing, vec!["详情图"]);
    let dir = tempfile::tempdir().unwrap();
    job.directory = dir.path().to_owned();
    job.format = ExportFormat::Zip;
    let dest = job.target();
    assert_eq!(dest.parent().unwrap(), dir.path());
    std::fs::write(&dest, b"existing").unwrap();
    let other = unique_target(&dest, ExportFormat::Zip).unwrap();
    assert_ne!(dest, other);
    assert_eq!(other.extension().unwrap(), "zip");
    assert_eq!(std::fs::read(dest).unwrap(), b"existing");
}

#[test]
fn cloud_and_disk_are_independent_including_partial_hits() {
    let mut p = project();
    assert_eq!(p.availability(now() - Duration::seconds(1), 0), Availability::Online);
    assert_eq!(p.availability(now(), 0), Availability::Expiring);
    assert_eq!(p.availability(p.expires_at, 0), Availability::Missing);
    p.is_readonly = true;
    assert_eq!(p.availability(now(), 1), Availability::Local);
    assert!(!p.writable(now()));
}

fn snapshot(id: &str, section: &str, status: &str, time: i64) -> Run {
    serde_json::from_value(json!({
        "id":id,"projectId":"p","targetSectionId":section,"runType":"repaint","status":status,
        "updatedAt":now()+Duration::seconds(time),"images":[{"sectionId":section,"state":"generated",
        "assetId":"y","downloadUrl":"https://signed.example/secret","internal":"hidden"}]
    }))
    .unwrap()
}

#[test]
fn parallel_edits_and_reordered_snapshots_cannot_reopen_finished_work() {
    let mut b = RunBook::default();
    assert!(b.apply(snapshot("1", "a", "RUNNING", 1)));
    assert!(!b.apply(snapshot("1", "a", "RUNNING", 1)));
    assert!(b.apply(snapshot("2", "b", "WAITING_INPUT", 2)));
    assert!(!b.apply(snapshot("2", "b", "RUNNING", 1)));
    assert!(b.locked("p", "a") && b.locked("p", "b"));
    assert!(!b.locked("other", "a"));
    assert!(b.apply(snapshot("1", "a", "PARTIAL", 3)));
    assert!(!b.apply(snapshot("1", "a", "RUNNING", 4)));
    assert!(!b.locked("p", "a"));
    assert_eq!(b.waiting("p").unwrap().status, Status::WaitingInput);
    let persisted: Value = serde_json::to_value(&b).unwrap();
    assert!(!persisted.to_string().contains("secret"));
    assert!(!persisted.to_string().contains("hidden"));
}

#[test]
fn partial_snapshot_preserves_total_until_every_slot_is_listed() {
    let mut run = snapshot("1", "a", "RUNNING", 1);
    run.run_type = "create".into();
    run.target_section_id = None;
    run.reserved_quota = 5;
    assert_eq!(run.label(), "已完成 1/5");
    run.reserved_quota = 0;
    assert_eq!(run.label(), "已完成 1/1");
}
#[test]
fn pasted_image_has_a_readable_label_and_keeps_its_private_file_path() {
    let mut draft = Draft::default();
    let dir = tempfile::tempdir().unwrap();
    let path = dir.path().join("fea25af7-b55e-40d7-9e04-62cd320ce245.png");
    image::DynamicImage::new_rgb8(20, 20).save(&path).unwrap();
    assert!(draft.import_pasted(path.clone()).is_empty());
    assert_eq!(draft.name(), "粘贴的商品图");
    assert_eq!(draft.sources[0].path.as_ref(), Some(&path));
}

#[test]
fn an_offline_export_restricts_an_unexpired_project_to_verified_local_results() {
    let p = project();
    let cached = ["x".to_owned(), "z".to_owned()].into();
    let job = toolbox_core::delivery::Delivery::cached(&p, None, &cached);
    assert_eq!(job.items.len(), 1);
    assert_eq!(job.items[0].asset_id, "z");
    assert_eq!(job.versions, ["02 · V1"]);
    assert_eq!(job.missing.len(), 1);
    assert_eq!(job.expires, 0);
    assert!(p.writable(now()));
}
