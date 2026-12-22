ALTER TABLE users
    ADD COLUMN IF NOT EXISTS logto_sub VARCHAR(64),
    ADD COLUMN IF NOT EXISTS has_password BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE users
    ALTER COLUMN password_hash SET DEFAULT '',
    ALTER COLUMN password_hash DROP NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_logto_sub
    ON users(logto_sub) WHERE logto_sub IS NOT NULL;
