use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct AuthTokensPayload {
    pub user_id: String,
    pub refresh_token: String,
    pub access_token: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct LocalSettingEntry {
    pub key: String,
    pub value: String,
    pub updated_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct ProjectMirrorRecord {
    pub project_id: String,
    pub user_id: String,
    pub name: String,
    pub hero_count: i64,
    pub detail_count: i64,
    pub cover_asset_id: Option<String>,
    pub cloud_expires_at: i64,
    pub synced_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CachedAssetRecord {
    pub asset_id: String,
    pub user_id: String,
    pub project_id: String,
    pub sha256: String,
    pub local_rel_path: String,
    pub thumb_rel_path: String,
    pub file_size: i64,
    pub mime_type: String,
    pub cloud_expires_at: i64,
    pub downloaded_at: i64,
    pub last_accessed_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CacheStoreRequest {
    pub user_id: String,
    pub project_id: String,
    pub asset_id: String,
    pub url: String,
    pub expected_sha256: Option<String>,
    pub mime_type: Option<String>,
    pub cloud_expires_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CachedAssetResult {
    pub asset_id: String,
    pub user_id: String,
    pub project_id: String,
    pub sha256: String,
    pub local_rel_path: String,
    pub thumb_rel_path: String,
    pub local_abs_path: String,
    pub thumb_abs_path: String,
    pub asset_url: String,
    pub thumb_url: String,
    pub file_size: i64,
    pub mime_type: String,
    pub cloud_expires_at: i64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(tag = "status", rename_all = "camelCase")]
pub enum CacheResolveResult {
    #[serde(rename = "hit", rename_all = "camelCase")]
    Hit { asset: Box<CachedAssetResult> },
    #[serde(rename = "miss", rename_all = "camelCase")]
    Miss { asset_id: String },
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CacheStats {
    pub cache_dir: String,
    pub total_bytes: u64,
    pub total_count: usize,
    pub redownloadable_bytes: u64,
    pub redownloadable_count: usize,
    pub expired_only_bytes: u64,
    pub expired_only_count: usize,
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "snake_case")]
pub enum CacheCleanupMode {
    Redownloadable7d,
    All,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CacheCleanupResult {
    pub freed_bytes: u64,
    pub deleted_count: usize,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct CacheChangeDirResult {
    pub new_dir: String,
    pub migrated_files: usize,
    pub migrated_bytes: u64,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct ReadAnnouncementRecord {
    pub user_id: String,
    pub announcement_id: String,
    pub read_at: i64,
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "lowercase")]
pub enum ExportFormat {
    Folder,
    Zip,
}

#[derive(Debug, Clone, Copy, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "UPPERCASE")]
pub enum ExportImageKind {
    Hero,
    Detail,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct ExportProductInfo {
    pub title: String,
    pub specifications: String,
    pub sale_quantity: Option<String>,
    pub composition_summary: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct ExportImageItem {
    pub asset_id: String,
    pub order_index: u32,
    pub kind: ExportImageKind,
    pub image_role: String,
    pub title: String,
    pub file_name: String,
    pub width: Option<u32>,
    pub height: Option<u32>,
    pub ratio_valid: Option<bool>,
    pub presigned_url: Option<String>,
    pub expected_sha256: Option<String>,
    pub mime_type: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct ExportProjectRequest {
    pub user_id: String,
    pub project_id: String,
    pub project_name: String,
    pub target_path: String,
    pub format: ExportFormat,
    pub cloud_expires_at: i64,
    pub product_info: ExportProductInfo,
    pub items: Vec<ExportImageItem>,
}

#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
#[serde(rename_all = "camelCase")]
pub struct ExportResult {
    pub output_path: String,
    pub exported_count: usize,
    pub hero_count: usize,
    pub detail_count: usize,
    pub fetched_from_cloud_count: usize,
    pub manifest_file: String,
}
