CREATE TABLE prompt_templates (
    key             VARCHAR(32) PRIMARY KEY,
    content         TEXT NOT NULL,
    default_content TEXT NOT NULL,
    version         INT NOT NULL DEFAULT 1,
    updated_by      UUID,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ai_providers (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name               VARCHAR(64) NOT NULL,
    pool_type          VARCHAR(24) NOT NULL CHECK (pool_type IN ('llm_vision', 'image_gen')),
    protocol           VARCHAR(32) NOT NULL CHECK (protocol IN (
                           'openai_responses', 'openai_chat', 'anthropic_messages',
                           'gemini_native', 'gemini_proxy', 'openai_images', 'evolink_tasks'
                       )),
    base_url           TEXT NOT NULL,
    api_key_encrypted  TEXT NOT NULL,
    model_id           VARCHAR(128) NOT NULL,
    extra_config       JSONB NOT NULL DEFAULT '{}'::jsonb,
    priority           INT NOT NULL DEFAULT 10,
    weight             INT NOT NULL DEFAULT 100 CHECK (weight > 0),
    max_concurrency    INT NOT NULL DEFAULT 10 CHECK (max_concurrency > 0),
    enabled            BOOLEAN NOT NULL DEFAULT true,
    circuit_state      VARCHAR(16) NOT NULL DEFAULT 'CLOSED' CHECK (circuit_state IN ('CLOSED', 'OPEN', 'HALF_OPEN')),
    circuit_open_until TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE provider_call_logs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id      UUID NOT NULL REFERENCES ai_providers(id),
    run_id           UUID REFERENCES generation_runs(id),
    stage            VARCHAR(32) NOT NULL,
    upstream_task_id VARCHAR(128),
    success          BOOLEAN NOT NULL,
    http_status      INT,
    error_code       VARCHAR(64),
    latency_ms       INT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_provider_logs_health ON provider_call_logs(provider_id, created_at DESC);
