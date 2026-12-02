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
    brief_signature CHAR(64),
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
    kind                VARCHAR(16) NOT NULL CHECK (kind IN ('HERO', 'DETAIL')),
    image_role          VARCHAR(24) NOT NULL CHECK (image_role IN ('catalog_main', 'catalog_aux', 'rich_detail')),
    title               VARCHAR(160) NOT NULL,
    objective           TEXT NOT NULL DEFAULT '',
    buyer_question      TEXT NOT NULL DEFAULT '',
    editable_copy       TEXT NOT NULL DEFAULT '',
    user_override_note  TEXT NOT NULL DEFAULT '',
    reference_asset_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    display_spec        JSONB,
    current_asset_id    UUID,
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
    is_active      BOOLEAN NOT NULL DEFAULT true,
    file_name      VARCHAR(255) NOT NULL,
    object_key     TEXT NOT NULL UNIQUE,
    etag           VARCHAR(128) NOT NULL DEFAULT '',
    sha256         CHAR(64) NOT NULL DEFAULT '',
    mime_type      VARCHAR(64) NOT NULL,
    file_size      BIGINT NOT NULL,
    width          INT,
    height         INT,
    ratio_valid    BOOLEAN,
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
    status            VARCHAR(24) NOT NULL CHECK (status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS', 'COMPLETED', 'PARTIAL', 'FAILED', 'INTERRUPTED', 'CANCELED')),
    stage             VARCHAR(32) NOT NULL DEFAULT 'PREPARE',
    rule_version      INT NOT NULL DEFAULT 13,
    frozen_rules      JSONB NOT NULL,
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

CREATE TABLE section_internal_prompts (
    section_id         UUID PRIMARY KEY REFERENCES project_sections(id) ON DELETE CASCADE,
    run_id             UUID NOT NULL REFERENCES generation_runs(id) ON DELETE CASCADE,
    storyboard_prompt  TEXT NOT NULL,
    dispatched_prompt  TEXT NOT NULL,
    reference_view     JSONB,
    recomposition_meta JSONB,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
