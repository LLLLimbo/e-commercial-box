use super::*;
impl Account {
    pub fn accept(&self, pending: &Pending, run: &Run) -> Result<()> {
        if run.project_id != pending.project_id || run.target_section_id != pending.section_id {
            return Err(ToolboxError::InvalidInput("run does not match intent".into()));
        }
        let mut conn = self.db.lock_conn()?;
        let tx = conn.transaction()?;
        let consumed = tx.execute(
            "DELETE FROM native_documents WHERE user_id=?1 AND kind='pending' AND id=?2",
            params![self.user, pending.key],
        )?;
        if consumed == 0 {
            return Ok(());
        }
        let recorded: bool = tx.query_row(
            "SELECT EXISTS(SELECT 1 FROM native_documents WHERE user_id=?1 AND kind='run' AND id=?2)",
            params![self.user, run.id],
            |r| r.get(0),
        )?;
        if !recorded {
            self.write(&tx, run)?;
        }
        if let Some(id) = &pending.draft_id {
            tx.execute(
                "DELETE FROM native_documents WHERE user_id=?1 AND kind IN ('draft','view') AND id=?2",
                params![self.user, id],
            )?;
        }
        tx.commit()?;
        drop(conn);
        if let Some(id) = &pending.draft_id {
            self.clean_images(id);
        }
        Ok(())
    }

    pub fn delete_project(&self, id: &str) -> Result<()> {
        let conn = self.db.lock_conn()?;
        let drafts = conn
            .prepare("SELECT id FROM native_documents WHERE user_id=?1 AND project_id=?2 AND kind='draft'")?
            .query_map(params![self.user, id], |row| row.get::<_, String>(0))?
            .collect::<rusqlite::Result<Vec<_>>>()?;
        conn.execute(
            "DELETE FROM native_documents WHERE user_id=?1 AND project_id=?2",
            params![self.user, id],
        )?;
        drop(conn);
        for id in drafts {
            self.clean_images(&id);
        }
        Ok(())
    }
}
