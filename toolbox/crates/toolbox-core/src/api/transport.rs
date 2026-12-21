use super::*;
impl Api {
    pub(crate) fn request(&self, method: Method, path: &str) -> reqwest::RequestBuilder {
        self.client
            .request(method, format!("{}{path}", self.base))
            .header("X-Client-Platform", &self.platform)
            .header("X-Client-Channel", "gpui")
            .header("X-Client-Version", VERSION)
    }

    pub(super) async fn auth_call<T: DeserializeOwned>(&self, path: &str, data: Value) -> Result<T> {
        self.check()?;
        let timeout = Duration::from_secs(if path == "/auth/refresh" { 8 } else { 30 });
        let res = self.request(Method::POST, path).json(&data).timeout(timeout).send().await?;
        self.decode(res).await
    }

    pub(super) async fn decode<T: DeserializeOwned>(&self, response: Response) -> Result<T> {
        let status = response.status();
        if status == StatusCode::UPGRADE_REQUIRED {
            self.blocked.store(true, Ordering::Release);
            return Err(ApiError::Upgrade);
        }
        let body = response.bytes().await?;
        let env = serde_json::from_slice::<Envelope>(&body);
        if !status.is_success() {
            let code = env.map(|e| e.code).unwrap_or_default();
            return Err(ApiError::Rejected { status: status.as_u16(), code });
        }
        let env = env.map_err(|_| ApiError::InvalidData)?;
        if env.code != "OK" {
            return Err(ApiError::Rejected { status: status.as_u16(), code: env.code });
        }
        serde_json::from_value(env.data).map_err(|_| ApiError::InvalidData)
    }

    pub(super) async fn send(
        &self,
        method: Method,
        path: &str,
        data: Option<&Value>,
        key: Option<&str>,
        stream: bool,
    ) -> Result<Response> {
        let mut token = self.access().await?;
        for attempt in 0..2 {
            self.check()?;
            let mut req = self.request(method.clone(), path).bearer_auth(&token);
            if let Some(data) = data {
                req = req.json(data);
            }
            if let Some(key) = key {
                req = req.header("Idempotency-Key", key);
            }
            if stream {
                req = req.header("Accept", "text/event-stream");
            } else {
                req = req.timeout(Duration::from_secs(if path.ends_with("/analyze") { 180 } else { 45 }));
            }
            let res = tokio::select! {
                _=self.stopped.cancelled()=>return Err(ApiError::Expired),
                res=req.send()=>res?,
            };
            if res.status() != StatusCode::UNAUTHORIZED {
                return Ok(res);
            }
            if attempt == 0 {
                token = self.refresh_if_needed(&token).await?;
            }
        }
        Err(ApiError::Expired)
    }

    pub(super) async fn get<T: DeserializeOwned>(&self, path: &str) -> Result<T> {
        self.decode(self.send(Method::GET, path, None, None, false).await?).await
    }
    pub(super) async fn write<T: DeserializeOwned>(
        &self,
        method: Method,
        path: &str,
        body: Value,
        key: Option<&str>,
    ) -> Result<T> {
        self.decode(self.send(method, path, Some(&body), key, false).await?).await
    }
    pub(super) async fn post<T: DeserializeOwned>(
        &self,
        path: &str,
        body: Value,
        key: Option<&str>,
    ) -> Result<T> {
        self.write(Method::POST, path, body, key).await
    }
}
