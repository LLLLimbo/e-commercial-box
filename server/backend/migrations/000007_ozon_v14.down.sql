ALTER TABLE project_sections DROP COLUMN IF EXISTS shot_role;
ALTER TABLE generation_runs ALTER COLUMN rule_version SET DEFAULT 13;
