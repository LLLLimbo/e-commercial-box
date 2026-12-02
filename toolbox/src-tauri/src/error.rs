use serde::Serialize;
use thiserror::Error;

#[derive(Debug, Error)]
pub enum ToolboxError {
    #[error("database error: {0}")]
    Database(String),

    #[error("io error: {0}")]
    Io(String),

    #[error("network error: {0}")]
    Network(String),

    #[error("integrity mismatch: expected {expected}, actual {actual}")]
    IntegrityMismatch { expected: String, actual: String },

    #[error("image decode/encode error: {0}")]
    Image(String),

    #[error("zip archive error: {0}")]
    Zip(String),

    #[error("secret store error: {0}")]
    SecretStore(String),

    #[error("invalid input: {0}")]
    InvalidInput(String),

    #[error("asset expired from cloud and missing locally: {0}")]
    AssetExpiredFromCloud(String),

    #[error("resource not found: {0}")]
    NotFound(String),

    #[error("updater error: {0}")]
    Updater(String),
}

impl ToolboxError {
    pub fn code(&self) -> &'static str {
        match self {
            Self::Database(_) => "DATABASE_ERROR",
            Self::Io(_) => "IO_ERROR",
            Self::Network(_) => "NETWORK_ERROR",
            Self::IntegrityMismatch { .. } => "INTEGRITY_MISMATCH",
            Self::Image(_) => "IMAGE_ERROR",
            Self::Zip(_) => "ZIP_ERROR",
            Self::SecretStore(_) => "SECRET_STORE_ERROR",
            Self::InvalidInput(_) => "INVALID_INPUT",
            Self::AssetExpiredFromCloud(_) => "ASSET_EXPIRED_FROM_CLOUD",
            Self::NotFound(_) => "NOT_FOUND",
            Self::Updater(_) => "UPDATER_ERROR",
        }
    }
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct CommandError {
    pub code: String,
    pub message: String,
}

impl From<ToolboxError> for CommandError {
    fn from(err: ToolboxError) -> Self {
        Self {
            code: err.code().to_string(),
            message: err.to_string(),
        }
    }
}

impl From<rusqlite::Error> for ToolboxError {
    fn from(err: rusqlite::Error) -> Self {
        Self::Database(err.to_string())
    }
}

impl From<std::io::Error> for ToolboxError {
    fn from(err: std::io::Error) -> Self {
        Self::Io(err.to_string())
    }
}

impl From<reqwest::Error> for ToolboxError {
    fn from(err: reqwest::Error) -> Self {
        Self::Network(err.to_string())
    }
}

impl From<image::ImageError> for ToolboxError {
    fn from(err: image::ImageError) -> Self {
        Self::Image(err.to_string())
    }
}

impl From<zip::result::ZipError> for ToolboxError {
    fn from(err: zip::result::ZipError) -> Self {
        Self::Zip(err.to_string())
    }
}

pub type Result<T> = std::result::Result<T, ToolboxError>;
