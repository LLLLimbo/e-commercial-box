DROP INDEX IF EXISTS idx_runs_section_active;
DROP INDEX IF EXISTS idx_runs_user_active;
DROP INDEX IF EXISTS idx_runs_queue_pending;

ALTER TABLE generation_runs
    DROP COLUMN IF EXISTS priority;
