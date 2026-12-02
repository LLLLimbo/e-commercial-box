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
    redeemed_count  INT NOT NULL DEFAULT 0,
    code_expires_at TIMESTAMPTZ,
    status          VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'voided')),
    created_by      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE redemption_codes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id        UUID NOT NULL REFERENCES redemption_batches(id),
    package_id      UUID NOT NULL REFERENCES packages(id),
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
