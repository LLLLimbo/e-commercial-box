ALTER TABLE generation_runs
    ADD COLUMN IF NOT EXISTS priority INT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_runs_queue_pending
    ON generation_runs(priority DESC, created_at ASC, id ASC)
    WHERE status = 'PENDING' AND lease_token IS NULL;

CREATE INDEX IF NOT EXISTS idx_runs_user_active
    ON generation_runs(user_id)
    WHERE status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS');

CREATE INDEX IF NOT EXISTS idx_runs_section_active
    ON generation_runs(target_section_id)
    WHERE target_section_id IS NOT NULL AND status IN ('PENDING', 'RUNNING');
