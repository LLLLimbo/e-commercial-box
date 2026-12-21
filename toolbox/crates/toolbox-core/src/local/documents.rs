mod images;
mod transactions;
use super::{Pending, ViewState};
use crate::{
    db::Database,
    error::{Result, ToolboxError},
    project::{Draft, Project},
    run::Run,
};
use rusqlite::{Connection, params};
use serde::{Serialize, de::DeserializeOwned};
use std::{collections::BTreeMap, sync::Arc};

#[derive(Clone)]
pub struct Account {
    pub(super) db: Arc<Database>,
    pub user: String,
    pub(super) draft_root: std::path::PathBuf,
}

#[derive(Default, Debug)]
pub struct Workspace {
    pub projects: Vec<Project>,
    pub drafts: Vec<Draft>,
    pub runs: Vec<Run>,
    pub pending: Vec<Pending>,
    pub views: BTreeMap<String, ViewState>,
    pub selected: String,
}

pub trait Document: Serialize + DeserializeOwned {
    const KIND: &'static str;
    fn id(&self) -> &str;
    fn project(&self) -> Option<&str> {
        Some(self.id())
    }
}

impl Document for Draft {
    const KIND: &'static str = "draft";
    fn id(&self) -> &str {
        &self.id
    }
    fn project(&self) -> Option<&str> {
        self.project_id.as_deref()
    }
}
impl Document for Project {
    const KIND: &'static str = "project";
    fn id(&self) -> &str {
        &self.id
    }
}
impl Document for ViewState {
    const KIND: &'static str = "view";
    fn id(&self) -> &str {
        &self.id
    }
}
impl Document for Pending {
    const KIND: &'static str = "pending";
    fn id(&self) -> &str {
        &self.key
    }
    fn project(&self) -> Option<&str> {
        Some(&self.project_id)
    }
}
impl Document for Run {
    const KIND: &'static str = "run";
    fn id(&self) -> &str {
        &self.id
    }
    fn project(&self) -> Option<&str> {
        Some(&self.project_id)
    }
}

impl Account {
    pub fn read(&self) -> Result<Workspace> {
        let selected =
            self.db.get_setting("native.selected", Some(&self.user))?.map(|s| s.value).unwrap_or_default();
        Ok(Workspace {
            projects: self.list()?,
            drafts: self.list()?,
            runs: self.list()?,
            pending: self.list()?,
            views: self.list::<ViewState>()?.into_iter().map(|v| (v.id.clone(), v)).collect(),
            selected,
        })
    }

    pub fn select(&self, id: &str) -> Result<()> {
        self.db.set_setting("native.selected", id, Some(&self.user))?;
        Ok(())
    }

    pub fn list<D: Document>(&self) -> Result<Vec<D>> {
        let conn = self.db.lock_conn()?;
        let mut stmt = conn.prepare(
            "SELECT payload FROM native_documents WHERE user_id=?1 AND kind=?2 ORDER BY updated DESC",
        )?;
        let mut items = Vec::new();
        let rows = stmt.query_map(params![self.user, D::KIND], |r| r.get::<_, String>(0))?;
        for row in rows {
            items.push(serde_json::from_str(&row?).map_err(|e| ToolboxError::Database(e.to_string()))?);
        }
        Ok(items)
    }

    fn write<D: Document>(&self, conn: &Connection, value: &D) -> Result<()> {
        let payload = serde_json::to_string(value).map_err(|e| ToolboxError::Database(e.to_string()))?;
        conn.execute(
            "INSERT OR REPLACE INTO native_documents(user_id,kind,id,project_id,payload,updated)
            VALUES (?1,?2,?3,?4,?5,?6)",
            params![
                self.user,
                D::KIND,
                value.id(),
                value.project(),
                payload,
                chrono::Utc::now().timestamp_micros()
            ],
        )?;
        Ok(())
    }

    pub fn save<D: Document>(&self, value: &D) -> Result<()> {
        let conn = self.db.lock_conn()?;
        self.write(&conn, value)
    }

    pub fn remove<D: Document>(&self, id: &str) -> Result<()> {
        self.db.lock_conn()?.execute(
            "DELETE FROM native_documents WHERE user_id=?1 AND kind=?2 AND id=?3",
            params![self.user, D::KIND, id],
        )?;
        if D::KIND == Draft::KIND {
            self.clean_images(id);
        }
        Ok(())
    }
}
