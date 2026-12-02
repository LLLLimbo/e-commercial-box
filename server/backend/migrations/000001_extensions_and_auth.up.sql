CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE users (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone               VARCHAR(20) NOT NULL UNIQUE,
    password_hash       TEXT NOT NULL,
    available_quota     BIGINT NOT NULL DEFAULT 0 CHECK (available_quota >= 0),
    frozen_quota        BIGINT NOT NULL DEFAULT 0 CHECK (frozen_quota >= 0),
    total_generated     BIGINT NOT NULL DEFAULT 0 CHECK (total_generated >= 0),
    status              VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    login_fail_count    INT NOT NULL DEFAULT 0,
    login_locked_until  TIMESTAMPTZ,
    redeem_fail_count   INT NOT NULL DEFAULT 0,
    redeem_locked_until TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash CHAR(64) NOT NULL UNIQUE,
    device_id          VARCHAR(128) NOT NULL,
    platform           VARCHAR(16) NOT NULL CHECK (platform IN ('windows', 'macos')),
    app_version        VARCHAR(32) NOT NULL,
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at         TIMESTAMPTZ NOT NULL,
    revoked_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_user_sessions_user_active ON user_sessions(user_id) WHERE revoked_at IS NULL;

CREATE TABLE sms_verifications (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone       VARCHAR(20) NOT NULL,
    purpose     VARCHAR(24) NOT NULL CHECK (purpose IN ('register', 'reset_password')),
    code_hash   CHAR(64) NOT NULL,
    client_ip   INET NOT NULL,
    attempts    INT NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_sms_phone_created ON sms_verifications(phone, created_at DESC);
CREATE INDEX idx_sms_ip_created ON sms_verifications(client_ip, created_at DESC);
