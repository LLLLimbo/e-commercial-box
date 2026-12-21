use super::*;
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AssetRequestKind {
    Original,
    Thumbnail,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ParsedAssetUri {
    pub user_id: String,
    pub asset_id: String,
    pub kind: AssetRequestKind,
}

pub fn parse_ozon_asset_uri(uri: &str) -> Result<ParsedAssetUri> {
    let without_scheme = uri
        .strip_prefix("ozonasset://")
        .ok_or_else(|| ToolboxError::InvalidInput("invalid ozonasset scheme".into()))?;
    let (path_part, query_part) = match without_scheme.split_once('?') {
        Some((p, q)) => (p, Some(q)),
        None => (without_scheme, None),
    };
    let mut parts = path_part.split('/').filter(|s| !s.is_empty());
    let _host = parts.next().ok_or_else(|| ToolboxError::InvalidInput("missing uri host".into()))?;
    let user_id = parts.next().ok_or_else(|| ToolboxError::InvalidInput("missing user_id segment".into()))?;
    let asset_id =
        parts.next().ok_or_else(|| ToolboxError::InvalidInput("missing asset_id segment".into()))?;
    if parts.next().is_some() {
        return Err(ToolboxError::InvalidInput("unexpected extra path segment".into()));
    }

    validate_safe_segment(user_id)?;
    validate_safe_segment(asset_id)?;

    let kind = match query_part {
        Some(q) if q.split('&').any(|kv| kv == "thumb=1" || kv == "thumb=true") => {
            AssetRequestKind::Thumbnail
        }
        _ => AssetRequestKind::Original,
    };

    Ok(ParsedAssetUri { user_id: user_id.to_string(), asset_id: asset_id.to_string(), kind })
}

pub(super) fn validate_safe_segment(seg: &str) -> Result<()> {
    if seg.is_empty()
        || seg == "."
        || seg == ".."
        || seg.contains("..")
        || seg.contains(':')
        || seg.contains('/')
        || seg.contains('\\')
        || seg.contains('\0')
    {
        return Err(ToolboxError::InvalidInput("unsafe path segment in asset uri".into()));
    }
    Ok(())
}
