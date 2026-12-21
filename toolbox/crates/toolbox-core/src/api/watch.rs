use super::{Api, ApiError, Result};
use crate::run::Run;
use eventsource_stream::Eventsource;
use futures_util::StreamExt;
use reqwest::Method;
use std::time::Duration;
use tokio::{
    sync::mpsc::Sender,
    time::{sleep, timeout},
};

impl Api {
    pub async fn watch_run(&self, project: &str, id: &str, tx: Sender<Run>) -> Result<()> {
        let mut backoff = 1;
        loop {
            self.check()?;
            let result = tokio::select! {
                _=self.stopped.cancelled()=>return Ok(()),
                _=tx.closed()=>return Ok(()),
                r=self.stream_once(project,id,&tx)=>r,
            };
            match result {
                Ok(()) => return Ok(()),
                Err(e) if e.gate() || e.missing() => return Err(e),
                _ => {}
            }
            match self.run(project, id).await {
                Ok(run) => {
                    let done = !run.status.active();
                    if tx.send(run).await.is_err() || done {
                        return Ok(());
                    }
                }
                Err(e) if e.gate() || e.missing() => return Err(e),
                Err(_) => {}
            }
            tokio::select! {
                _=self.stopped.cancelled()=>return Ok(()),
                _=tx.closed()=>return Ok(()),
                _=sleep(Duration::from_secs(backoff))=>{},
            }
            backoff = (backoff * 2).min(30);
        }
    }

    async fn stream_once(&self, project: &str, id: &str, tx: &Sender<Run>) -> Result<()> {
        let path = format!("/projects/{project}/runs/{id}/events");
        let res = timeout(Duration::from_secs(20), self.send(Method::GET, &path, None, None, true))
            .await
            .map_err(|_| ApiError::Network)??;
        if !res.status().is_success() {
            return self.decode(res).await;
        }
        let mut events = res.bytes_stream().eventsource();
        loop {
            // The broker can drop frames. Only a snapshot may change state or finish a task.
            let run = match timeout(Duration::from_secs(25), events.next()).await {
                Ok(Some(Ok(event))) if event.event == "snapshot" => {
                    serde_json::from_str::<Run>(&event.data).map_err(|_| ApiError::InvalidData)?
                }
                Ok(None | Some(Err(_))) => return Err(ApiError::Network),
                Ok(Some(Ok(event)))
                    if !matches!(
                        event.event.as_str(),
                        "stage_changed" | "image_ready" | "image_failed" | "run_waiting" | "run_completed"
                    ) =>
                {
                    continue;
                }
                _ => self.run(project, id).await?,
            };
            if run.project_id != project || run.id != id {
                return Err(ApiError::InvalidData);
            }
            let done = !run.status.active();
            if tx.send(run).await.is_err() || done {
                return Ok(());
            }
        }
    }
}
