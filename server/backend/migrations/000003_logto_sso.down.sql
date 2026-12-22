DROP INDEX IF EXISTS idx_users_logto_sub;

UPDATE users SET password_hash = '' WHERE password_hash IS NULL;

ALTER TABLE users
    ALTER COLUMN password_hash SET DEFAULT '',
    ALTER COLUMN password_hash SET NOT NULL;

ALTER TABLE users
    DROP COLUMN IF EXISTS has_password,
    DROP COLUMN IF EXISTS logto_sub;
