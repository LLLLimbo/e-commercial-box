CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. 用户与多端会话
CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone           VARCHAR(20) NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    available_quota BIGINT NOT NULL DEFAULT 0 CHECK (available_quota >= 0),
    frozen_quota    BIGINT NOT NULL DEFAULT 0 CHECK (frozen_quota >= 0),
    total_generated BIGINT NOT NULL DEFAULT 0 CHECK (total_generated >= 0),
    status          VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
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

-- 2. 商业化套餐、兑换码与不可篡改账本
CREATE TABLE packages (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                VARCHAR(64) NOT NULL,
    display_price_cents INT NOT NULL CHECK (display_price_cents >= 0),
    quota_amount        BIGINT NOT NULL CHECK (quota_amount > 0),
    status              VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    sort_order          INT NOT NULL DEFAULT 0,
    remark              TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE redemption_batches (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    package_id      UUID NOT NULL REFERENCES packages(id),
    batch_name      VARCHAR(100) NOT NULL,
    channel_tag     VARCHAR(64) NOT NULL DEFAULT 'taobao',
    total_count     INT NOT NULL CHECK (total_count > 0),
    code_expires_at TIMESTAMPTZ,
    status          VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'voided')),
    created_by      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE redemption_codes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id        UUID NOT NULL REFERENCES redemption_batches(id),
    code_hash       CHAR(64) NOT NULL UNIQUE,
    code_mask       VARCHAR(24) NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'unused' CHECK (status IN ('unused', 'redeemed', 'voided')),
    redeemed_by     UUID REFERENCES users(id),
    redeemed_at     TIMESTAMPTZ,
    redeemed_device VARCHAR(128),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_redemption_codes_batch ON redemption_codes(batch_id, status);

CREATE TABLE quota_ledger (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id),
    idempotency_key VARCHAR(128) NOT NULL UNIQUE,
    change_type     VARCHAR(24) NOT NULL CHECK (change_type IN ('redeem', 'reserve', 'deduct', 'release', 'admin_adjust')),
    delta_available BIGINT NOT NULL,
    delta_frozen    BIGINT NOT NULL DEFAULT 0,
    balance_after   BIGINT NOT NULL,
    frozen_after    BIGINT NOT NULL,
    ref_type        VARCHAR(32),
    ref_id          UUID,
    description     VARCHAR(255) NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_quota_ledger_user_time ON quota_ledger(user_id, created_at DESC);
CREATE INDEX idx_quota_ledger_ref ON quota_ledger(ref_id) WHERE ref_id IS NOT NULL;

-- 3. Ozon 核心业务（含 7 天清理控制与分镜内部提示词隔离列）
CREATE TABLE projects (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id),
    name            VARCHAR(120) NOT NULL,
    ozon_product    JSONB NOT NULL DEFAULT '{}'::jsonb,
    ozon_references JSONB NOT NULL DEFAULT '[]'::jsonb,
    user_direction  TEXT NOT NULL DEFAULT '',
    hero_count      INT NOT NULL DEFAULT 5 CHECK (hero_count BETWEEN 0 AND 10),
    detail_count    INT NOT NULL DEFAULT 0 CHECK (detail_count BETWEEN 0 AND 20),
    advanced_mode   BOOLEAN NOT NULL DEFAULT false,
    identity_hash   CHAR(64),
    brief_cache     JSONB,
    reanalyze_count INT NOT NULL DEFAULT 0 CHECK (reanalyze_count >= 0),
    cloned_from_id  UUID REFERENCES projects(id),
    expires_at      TIMESTAMPTZ NOT NULL,
    deleted_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (hero_count + detail_count >= 1)
);
CREATE INDEX idx_projects_user_list ON projects(user_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_identity_hash ON projects(user_id, identity_hash, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE project_sections (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id          UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    order_index         INT NOT NULL,
    image_role          VARCHAR(24) NOT NULL CHECK (image_role IN ('catalog_main', 'catalog_aux', 'rich_detail')),
    kind                VARCHAR(16) GENERATED ALWAYS AS (
                            CASE WHEN image_role = 'rich_detail' THEN 'DETAIL' ELSE 'HERO' END
                        ) STORED,
    shot_role           VARCHAR(32) NOT NULL DEFAULT '',
    title               VARCHAR(160) NOT NULL,
    objective           TEXT NOT NULL DEFAULT '',
    buyer_question      TEXT NOT NULL DEFAULT '',
    editable_copy       TEXT NOT NULL DEFAULT '',
    user_override_note  TEXT NOT NULL DEFAULT '',
    reference_asset_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    display_spec        JSONB,
    current_asset_id    UUID,
    internal_prompt     JSONB,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (project_id, order_index)
);

CREATE TABLE project_assets (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id     UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id        UUID NOT NULL REFERENCES users(id),
    section_id     UUID REFERENCES project_sections(id) ON DELETE SET NULL,
    run_id         UUID,
    kind           VARCHAR(24) NOT NULL CHECK (kind IN ('source_main', 'source_ref', 'generated')),
    sort_order     INT NOT NULL DEFAULT 0,
    version_number INT NOT NULL DEFAULT 1,
    file_name      VARCHAR(255) NOT NULL,
    object_key     TEXT NOT NULL UNIQUE,
    etag           VARCHAR(128) NOT NULL DEFAULT '',
    sha256         CHAR(64) NOT NULL DEFAULT '',
    mime_type      VARCHAR(64) NOT NULL,
    file_size      BIGINT NOT NULL,
    width          INT,
    height         INT,
    public_meta    JSONB NOT NULL DEFAULT '{}'::jsonb,
    expires_at     TIMESTAMPTZ NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_project_assets_project ON project_assets(project_id, kind, sort_order);

CREATE TABLE generation_runs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id        UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id           UUID NOT NULL REFERENCES users(id),
    idempotency_key   VARCHAR(128) NOT NULL UNIQUE,
    run_type          VARCHAR(24) NOT NULL CHECK (run_type IN ('create', 'recompose', 'repaint', 'replay')),
    target_section_id UUID REFERENCES project_sections(id),
    priority          INT NOT NULL DEFAULT 0,
    status            VARCHAR(24) NOT NULL CHECK (status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS', 'COMPLETED', 'PARTIAL', 'FAILED', 'INTERRUPTED', 'CANCELED')),
    stage             VARCHAR(32) NOT NULL DEFAULT 'PREPARE',
    rule_version      INT NOT NULL DEFAULT 14,
    checkpoint        JSONB NOT NULL DEFAULT '{}'::jsonb,
    reserved_quota    INT NOT NULL DEFAULT 0,
    deducted_quota    INT NOT NULL DEFAULT 0,
    lease_token       UUID,
    lease_until       TIMESTAMPTZ,
    error_code        VARCHAR(64),
    error_message     TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_runs_project_created ON generation_runs(project_id, created_at DESC);
CREATE INDEX idx_runs_lease ON generation_runs(status, lease_until) WHERE status IN ('PENDING', 'RUNNING');
CREATE INDEX idx_runs_queue_pending ON generation_runs(priority DESC, created_at ASC, id ASC) WHERE status = 'PENDING' AND lease_token IS NULL;
CREATE INDEX idx_runs_user_active ON generation_runs(user_id) WHERE status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS');
CREATE INDEX idx_runs_section_active ON generation_runs(target_section_id) WHERE target_section_id IS NOT NULL AND status IN ('PENDING', 'RUNNING');

-- 4. AI 供应商路由与系统提示词
CREATE TABLE prompt_templates (
    key             VARCHAR(32) PRIMARY KEY,
    content         TEXT NOT NULL,
    default_content TEXT NOT NULL,
    version         INT NOT NULL DEFAULT 1,
    updated_by      UUID,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ai_providers (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name              VARCHAR(64) NOT NULL,
    pool_type         VARCHAR(24) NOT NULL CHECK (pool_type IN ('llm_vision', 'image_gen')),
    protocol          VARCHAR(32) NOT NULL CHECK (protocol IN (
                          'openai_responses', 'openai_chat', 'anthropic_messages',
                          'gemini_native', 'gemini_proxy', 'openai_images', 'evolink_tasks'
                      )),
    base_url          TEXT NOT NULL,
    api_key_encrypted TEXT NOT NULL,
    model_id          VARCHAR(128) NOT NULL,
    extra_config      JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority          INT NOT NULL DEFAULT 10,
    weight            INT NOT NULL DEFAULT 100 CHECK (weight > 0),
    max_concurrency    INT NOT NULL DEFAULT 10 CHECK (max_concurrency > 0),
    enabled           BOOLEAN NOT NULL DEFAULT true,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 5. 运营配置与管理后台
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
CREATE INDEX idx_admin_audit_logs_created ON admin_audit_logs(created_at DESC);
