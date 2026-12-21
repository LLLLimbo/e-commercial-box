use super::{Api, Page, Result};
use crate::{
    project::{Brief, Project},
    run::{ActiveRun, CopyPage, EditMode, Run},
};
use reqwest::Method;
use serde_json::{Value, json};

impl Api {
    pub async fn projects(&self, page: usize) -> Result<Page<Project>> {
        self.get(&format!("/projects?page={page}&pageSize=50")).await
    }

    pub async fn project(&self, id: &str) -> Result<Project> {
        self.get(&format!("/projects/{id}")).await
    }

    pub async fn delete_project(&self, id: &str) -> Result<()> {
        self.write::<Value>(Method::DELETE, &format!("/projects/{id}"), json!({}), None).await?;
        Ok(())
    }

    pub async fn clone_project(&self, id: &str, key: &str) -> Result<Project> {
        self.post(&format!("/projects/{id}/clone"), json!({}), Some(key)).await
    }

    pub async fn analyze(&self, id: &str) -> Result<Brief> {
        self.post(&format!("/projects/{id}/analyze"), json!({}), None).await
    }

    pub async fn download_url(&self, id: &str) -> Result<String> {
        let data: Value = self.get(&format!("/assets/{id}/download-url")).await?;
        data["downloadUrl"].as_str().map(String::from).ok_or(super::ApiError::InvalidData)
    }

    pub async fn start_run(&self, project: &str, key: &str) -> Result<Run> {
        self.post(&format!("/projects/{project}/runs"), json!({}), Some(key)).await
    }

    pub async fn active_runs(&self) -> Result<Vec<ActiveRun>> {
        Ok(self.get::<Page<ActiveRun>>("/runs/active").await?.items)
    }

    pub async fn lookup(&self, key: &str) -> Result<Option<Run>> {
        #[derive(serde::Deserialize)]
        struct Lookup {
            item: Option<Run>,
        }
        let response = self.send(Method::GET, "/runs/lookup", None, Some(key), false).await?;
        Ok(self.decode::<Lookup>(response).await?.item)
    }

    pub async fn run(&self, project: &str, id: &str) -> Result<Run> {
        self.get(&format!("/projects/{project}/runs/{id}")).await
    }

    pub async fn answer(&self, id: &str, answer: &str, skip: bool) -> Result<Run> {
        self.post(&format!("/runs/{id}/answers"), json!({"answer":answer,"skip":skip}), None).await
    }

    pub async fn confirm(&self, id: &str, pages: &[CopyPage]) -> Result<Run> {
        self.post(&format!("/runs/{id}/confirm-copy"), json!({"pages":pages}), None).await
    }

    pub async fn cancel(&self, id: &str) -> Result<Run> {
        self.post(&format!("/runs/{id}/cancel"), json!({}), None).await
    }

    pub async fn resume(&self, id: &str) -> Result<Run> {
        self.post(&format!("/runs/{id}/resume"), json!({}), None).await
    }

    pub async fn refine(&self, section: &str, mode: EditMode, instruction: &str, key: &str) -> Result<Run> {
        let path = format!("/sections/{section}/{}", mode.path());
        self.post(&path, json!({"instruction":instruction}), Some(key)).await
    }

    pub async fn activate(&self, section: &str, asset: &str) -> Result<()> {
        let path = format!("/sections/{section}/versions/{asset}/activate");
        self.write::<Value>(Method::PATCH, &path, json!({}), None).await?;
        Ok(())
    }
}
