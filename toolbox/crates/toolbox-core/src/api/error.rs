use crate::error::ToolboxError;
use thiserror::Error;

pub type Result<T> = std::result::Result<T, ApiError>;

#[derive(Debug, Error)]
pub enum ApiError {
    #[error("连接中断，请检查网络并同步最新状态")]
    Network,
    #[error("服务返回的数据不完整，请重新同步")]
    InvalidData,
    #[error("登录已失效，请重新登录")]
    Expired,
    #[error("请更新客户端后继续使用云端服务")]
    Upgrade,
    #[error("{}",friendly(.code))]
    Rejected { status: u16, code: String },
    #[error("{0}")]
    Input(String),
    #[error("未能读写本机数据，请检查可用空间和访问权限")]
    Local(#[from] ToolboxError),
}

impl ApiError {
    pub fn uncertain(&self) -> bool {
        matches!(self, Self::Network | Self::InvalidData | Self::Rejected { status: 500..=599, .. })
    }
    pub fn missing(&self) -> bool {
        matches!(self, Self::Rejected { status: 404, .. })
    }
    pub fn gate(&self) -> bool {
        matches!(self, Self::Upgrade | Self::Expired)
    }
}

fn friendly(code: &str) -> &'static str {
    match code {
        "UNAUTHORIZED" => "手机号、密码或验证码不正确",
        "FORBIDDEN" => "当前账号无法进行该操作",
        "NOT_FOUND" => "内容不存在或已被删除",
        "INVALID_ARGUMENT" => "请检查填写的内容和图片格式",
        "ACCOUNT_LOCKED" => "账号已锁定，请联系售后",
        "SMS_RATE_LIMITED" | "RATE_LIMITED" => "操作频繁，请稍后重试",
        "QUOTA_INSUFFICIENT" | "ZERO_QUOTA_BLOCKED" => "可用额度不足，请减少张数或兑换额度",
        "REANALYZE_LIMIT_EXCEEDED" => "本项目重新识别次数已用完",
        "PROJECT_READONLY_EXPIRED" | "ASSET_EXPIRED_FROM_CLOUD" => "云端文件已到期，仅可查看或导出本机副本",
        "REDEEM_INVALID_OR_USED" => "兑换码无效、已过期或已使用",
        "FILE_TOO_LARGE" => "图片超过大小限制",
        "UNSUPPORTED_MEDIA_TYPE" => "请选择有效的 PNG、JPEG 或 WebP 图片",
        "IDEMPOTENCY_CONFLICT" | "CONFLICT" => "状态已变化，请同步后再操作",
        "PASSWORD_ALREADY_SET" => "已设置过密码，请使用修改密码",
        "LEGACY_AUTH_DISABLED" => "当前版本登录方式已升级，请使用新版重新登录",
        _ => "服务暂时不可用，请稍后同步",
    }
}

impl From<reqwest::Error> for ApiError {
    fn from(_: reqwest::Error) -> Self {
        Self::Network
    }
}
impl From<std::io::Error> for ApiError {
    fn from(err: std::io::Error) -> Self {
        Self::Local(err.into())
    }
}
impl From<tokio::task::JoinError> for ApiError {
    fn from(_: tokio::task::JoinError) -> Self {
        Self::Input("本机任务未能完成".into())
    }
}
