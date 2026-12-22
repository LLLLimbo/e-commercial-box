use super::{ApiError, Result};
use reqwest::Url;
use std::time::Duration;
use tokio::{
    io::{AsyncReadExt, AsyncWriteExt},
    net::{TcpListener, TcpStream},
    time::Instant,
};
use tokio_util::sync::CancellationToken;

const MAX_REQUEST_BYTES: usize = 8192;

pub async fn bind_loopback(ports: &[u16]) -> Result<(TcpListener, String)> {
    for &port in ports {
        if let Ok(listener) = TcpListener::bind(("127.0.0.1", port)).await {
            return Ok((listener, format!("http://127.0.0.1:{port}/callback")));
        }
    }
    Err(ApiError::Input("本地登录回调端口被占用，请关闭其他正在登录的窗口后重试".into()))
}

pub async fn wait_for_callback(
    listener: TcpListener,
    expected_state: &str,
    cancel: CancellationToken,
    timeout: Duration,
) -> Result<String> {
    let deadline = Instant::now() + timeout;
    loop {
        let accepted = tokio::select! {
            _ = cancel.cancelled() => return Err(ApiError::Input("已取消登录".into())),
            _ = tokio::time::sleep_until(deadline) => {
                return Err(ApiError::Input("登录等待超时，请重试".into()));
            }
            res = listener.accept() => res.map_err(|_| ApiError::Network)?,
        };
        let (mut stream, _) = accepted;
        let target = tokio::select! {
            _ = cancel.cancelled() => return Err(ApiError::Input("已取消登录".into())),
            _ = tokio::time::sleep_until(deadline) => {
                return Err(ApiError::Input("登录等待超时，请重试".into()));
            }
            res = read_request_target(&mut stream) => res,
        };
        let Some(target) = target else {
            continue;
        };
        if target != "/callback" && !target.starts_with("/callback?") {
            let _ = stream
                .write_all(b"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
                .await;
            continue;
        }
        return handle_callback(&mut stream, &target, expected_state).await;
    }
}

async fn read_request_target(stream: &mut TcpStream) -> Option<String> {
    let mut buf = Vec::with_capacity(1024);
    let mut chunk = [0u8; 1024];
    let deadline = Instant::now() + Duration::from_secs(5);
    while buf.len() < MAX_REQUEST_BYTES {
        let remain = (MAX_REQUEST_BYTES - buf.len()).min(chunk.len());
        let n = tokio::time::timeout_at(deadline, stream.read(&mut chunk[..remain])).await.ok()?.ok()?;
        if n == 0 {
            break;
        }
        buf.extend_from_slice(&chunk[..n]);
        if buf.windows(4).any(|w| w == b"\r\n\r\n") {
            break;
        }
    }
    if buf.is_empty() {
        return None;
    }
    let req = std::str::from_utf8(&buf).ok()?;
    let mut parts = req.lines().next()?.split_whitespace();
    let method = parts.next()?;
    let target = parts.next()?;
    if method != "GET" {
        return None;
    }
    Some(target.to_owned())
}

async fn handle_callback(stream: &mut TcpStream, target: &str, expected_state: &str) -> Result<String> {
    let Ok(url) = Url::parse(&format!("http://127.0.0.1{target}")) else {
        write_html(stream, 400, "登录请求无效", "请返回熊掌柜工具箱重试。").await;
        return Err(ApiError::InvalidData);
    };
    let mut code = None;
    let mut state = None;
    let mut error = None;
    for (k, v) in url.query_pairs() {
        match k.as_ref() {
            "code" => code = Some(v.into_owned()),
            "state" => state = Some(v.into_owned()),
            "error" => error = Some(v.into_owned()),
            _ => {}
        }
    }
    if state.as_deref() != Some(expected_state) {
        write_html(stream, 400, "登录校验失败", "安全校验未通过，请返回熊掌柜工具箱重新发起登录。").await;
        return Err(ApiError::Input("登录校验失败，请重试".into()));
    }
    if error.is_some() {
        write_html(stream, 400, "已取消登录", "你可以关闭此页面，返回熊掌柜工具箱重试。").await;
        return Err(ApiError::Input("已取消或拒绝登录授权".into()));
    }
    let Some(code) = code.filter(|c| !c.trim().is_empty()) else {
        write_html(stream, 400, "未收到授权码", "请返回熊掌柜工具箱重新登录。").await;
        return Err(ApiError::InvalidData);
    };
    write_html(stream, 200, "登录成功", "认证已完成，请返回熊掌柜 Ozon 工具箱继续使用，此页面可安全关闭。")
        .await;
    Ok(code)
}

async fn write_html(stream: &mut TcpStream, status: u16, title: &str, message: &str) {
    let reason = if status == 200 { "OK" } else { "Bad Request" };
    let body = format!(
        "<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\">\
<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">\
<title>{title} - 熊掌柜</title>\
<style>body{{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;\
background:#F0F4F9;color:#14263E;font-family:-apple-system,BlinkMacSystemFont,'Microsoft YaHei UI',sans-serif}}\
.card{{background:#FFF;border-radius:16px;padding:36px 40px;max-width:420px;text-align:center;\
box-shadow:0 8px 30px rgba(18,89,203,.08)}}h1{{margin:0 0 12px;font-size:20px;color:#1259CB}}\
p{{margin:0;font-size:14px;line-height:1.6;color:#51657F}}\
@media(prefers-color-scheme:dark){{body{{background:#131314;color:#EFF3FA}}\
.card{{background:#1E1F20;box-shadow:none}}h1{{color:#A8C7FA}}p{{color:#ABB8CD}}}}</style></head>\
<body><div class=\"card\"><h1>{title}</h1><p>{message}</p></div></body></html>"
    );
    let head = format!(
        "HTTP/1.1 {status} {reason}\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: {}\r\nConnection: close\r\n\r\n",
        body.len()
    );
    let _ = stream.write_all(head.as_bytes()).await;
    let _ = stream.write_all(body.as_bytes()).await;
    let _ = stream.flush().await;
    let _ = stream.shutdown().await;
}
