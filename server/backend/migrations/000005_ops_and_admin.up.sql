CREATE TABLE announcements (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title        VARCHAR(160) NOT NULL,
    body_md      TEXT NOT NULL,
    level        VARCHAR(16) NOT NULL CHECK (level IN ('info', 'warning', 'urgent')),
    display_mode VARCHAR(16) NOT NULL CHECK (display_mode IN ('banner', 'modal', 'inbox')),
    is_pinned    BOOLEAN NOT NULL DEFAULT false,
    starts_at    TIMESTAMPTZ NOT NULL,
    ends_at      TIMESTAMPTZ NOT NULL,
    status       VARCHAR(16) NOT NULL DEFAULT 'published' CHECK (status IN ('draft', 'published', 'offline')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE app_releases (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform             VARCHAR(24) NOT NULL CHECK (platform IN ('windows-x86_64', 'macos-aarch64', 'macos-x86_64')),
    version              VARCHAR(32) NOT NULL,
    min_required_version VARCHAR(32) NOT NULL,
    is_force             BOOLEAN NOT NULL DEFAULT false,
    release_notes        TEXT NOT NULL,
    oss_object_key       TEXT NOT NULL,
    download_url         TEXT NOT NULL,
    ed25519_signature    TEXT NOT NULL,
    status               VARCHAR(16) NOT NULL DEFAULT 'published' CHECK (status IN ('draft', 'published')),
    published_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (platform, version)
);

CREATE TABLE support_groups (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name          VARCHAR(64) NOT NULL,
    tag           VARCHAR(32) NOT NULL DEFAULT '',
    description   VARCHAR(255) NOT NULL DEFAULT '',
    join_status   VARCHAR(16) NOT NULL DEFAULT 'open' CHECK (join_status IN ('open', 'full')),
    qr_object_key TEXT NOT NULL,
    qr_public_url TEXT NOT NULL,
    sort_order    INT NOT NULL DEFAULT 0,
    enabled       BOOLEAN NOT NULL DEFAULT true,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admins (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      VARCHAR(64) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          VARCHAR(32) NOT NULL DEFAULT 'super_admin',
    enabled       BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admin_audit_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id    UUID NOT NULL REFERENCES admins(id),
    action      VARCHAR(64) NOT NULL,
    target_type VARCHAR(32) NOT NULL,
    target_id   VARCHAR(64) NOT NULL,
    detail      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
