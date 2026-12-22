# 熊掌柜Ozon工具箱 — 系统架构、数据库与 API 契约设计文档

## v2.1.0 Logto Cloud SSO 架构增量

自 `v2.1.0` 起，客户端账号认证迁移至托管版 **Logto Cloud**（详见 [v2.1.0 发布说明](releases/v2.1.0.md)）：

- **双模式 JWT 验签**：`LOGTO_API_RESOURCE` 留空（Free Plan 默认）时桌面端请求 `prompt=consent` 并使用 ES384 OIDC `id_token`（`aud` 匹配 `AllowedClientIDs`）；配置非空资源时切换为 `access_token`。服务端 `internal/service/auth/logto_jwks.go` 仅接受 `ES384` / `RS256`，校验 `iss`/`exp`/`aud` 与 PostgreSQL 实时 `users.status`。
- **桌面端 PKCE Loopback**：`toolbox-core` 实现 `oidc.rs` / `oidc_token.rs` / `oidc_loopback.rs` / `sso.rs`，监听 `127.0.0.1:41731..=41735` 并校验 `state`/`nonce`；刷新令牌轮换后先以 `access_token = None` 持久化再拉取 `/api/v1/auth/me` 以保障离线容错；保留 `AuthTokensPayload` 字段不变以兼容隔离的旧版 Tauri。
- **数据库与迁移**：`000003_logto_sso.up.sql` 新增 `users.logto_sub`（部分唯一索引）与 `users.has_password`，允许 `password_hash` 为空；存量用户通过 `server/backend/cmd/migrate-logto`（`--dry-run`/`--qps`/`--limit`）导入 Argon2id 哈希与禁用状态。
- **Webhook 与后台解耦**：`POST /api/v1/webhooks/logto` 使用原始请求体常量时间 HMAC-SHA256 验签（处理 `User.SuspensionStatus.Updated`、`User.Data.Updated`、`User.Deleted`）；管理后台保持独立 `admins` 表与 `ADMIN_JWT_SECRET`，启用/禁用 SSO 用户时单向同步至 Logto。
- **新增/调整路由**：`GET /api/v1/auth/config`、`GET /api/v1/auth/me`、`POST /api/v1/auth/password/set`、`POST /api/v1/webhooks/logto`；`AUTH_LEGACY_ENABLED=false` 时旧版 `/auth/{sms/send,register,login,refresh,password/reset}` 返回 `410 LEGACY_AUTH_DISABLED`。

## 原生 GPUI 客户端

[toolbox-desktop](../toolbox/crates/toolbox-desktop/src/main.rs) 管理 GPUI 窗口、账号会话、商品工作区和图片队列。[toolbox-core](../toolbox/crates/toolbox-core/src/lib.rs) 封装存储、网络、任务、导出和升级校验。两者以 Rust 类型传递数据。旧端通过 [src-tauri](../toolbox/src-tauri/src/lib.rs) 复用本地模块。

- [SQLite 版本 2](../toolbox/crates/toolbox-core/src/local/mod.rs) 增加 `native_documents`，主键为 `(user_id, kind, id)`。首次打开已有旧库时创建一致性备份。原有缓存路径和凭据服务名见[数据与恢复](gpui-desktop.md#数据与恢复)。
- `GET /api/v1/runs/active` 按账号列出活动任务。`GET /api/v1/runs/lookup` 接收原请求的 `Idempotency-Key` 并返回匹配任务或空项。两个查询排除已删除项目。状态和可编辑文案以任务详情与事件快照为准。
- `X-Client-Channel: gpui` 配合既有平台和版本请求头选择原生版本策略。原生安装包使用[独立更新渠道](gpui-desktop.md#分发)。

## v1.0 架构基线

> **文档状态**：已定稿（v1.0 基线）  
> **技术栈依据**：`AGENTS.md`（Rust + Tauri v2.2.0 + SQLite 客户端；Go 1.27.3 + Gin v1.12.0 + PostgreSQL 17 服务端；React Ant Design Pro 6.0.3 管理后台；Aliyun OSS / RustFS S3 兼容存储）  
> **前置基线**：[product-design.md](./product-design.md)、[ui-ux-design.md](./ui-ux-design.md)

---

## 1. 工程结构与容器化开发拓扑

### 1.1 Monorepo 目录规划

```text
e-commercial-box/
├── AGENTS.md
├── docker-compose.yml                  # 本地容器化开发/测试栈 (PostgreSQL 17 + RustFS + Go API)
├── .github/
│   └── workflows/
│       ├── ci.yml                      # Go 单测/集成测试 + ast-metrics + Rust test/clippy + 前端构建 + 版本一致性校验
│       └── release.yml                 # Tag 触发：先跑全量 CI，再并行构建服务端/管理后台/双端客户端并发布 GitHub Release
├── docs/
│   ├── product-design.md
│   ├── ui-ux-design.md
│   └── technical-architecture.md
├── server/
│   ├── backend/                        # Go 1.27.3 + Gin v1.12.0 模块化单体服务
│   │   ├── cmd/
│   │   │   └── api/main.go             # 入口：配置加载、依赖注入、HTTP 服务与后台巡检协程
│   │   ├── migrations/                 # PostgreSQL 17 SQL 迁移脚本 (golang-migrate)
│   │   ├── internal/
│   │   │   ├── config/                 # 环境变量与校验
│   │   │   ├── domain/                 # 纯领域模型与错误码（零外部依赖）
│   │   │   ├── store/pg/               # PostgreSQL 仓储实现与事务管理器
│   │   │   ├── service/
│   │   │   │   ├── auth/               # 阿里云短信、注册、密码登录、多端 JWT 会话
│   │   │   │   ├── billing/            # 永久套餐、兑换码生成/核销、两阶段可靠扣费账本
│   │   │   │   ├── ozon/               # Ozon Rule V13 核心规则、工作流状态机、纯 Go 图像处理
│   │   │   │   ├── router/             # 多上游供应商池、加权主备路由、熔断器
│   │   │   │   ├── storage/            # S3 统一适配器（Aliyun OSS / RustFS）
│   │   │   │   ├── ops/                # 公告、双端版本、售后微信群动态配置
│   │   │   │   └── admin/              # 管理后台业务聚合与审计日志
│   │   │   ├── provider/
│   │   │   │   ├── text/               # openai_responses / openai_chat / anthropic / gemini_native
│   │   │   │   └── image/              # gemini_native / gemini_proxy / openai_images / evolink_tasks
│   │   │   └── http/
│   │   │       ├── middleware/         # JWT 鉴权、Admin RBAC、版本门禁、幂等、限流、安全响应头
│   │   │       ├── clientapi/          # /api/v1/* 客户端路由（严格脱敏 DTO）
│   │   │       └── adminapi/           # /admin/api/v1/* 管理后台路由
│   │   └── Dockerfile
│   └── admin/                          # React Ant Design Pro 6.0.3 管理后台
│       ├── config/
│       └── src/
│           ├── pages/                  # 仪表盘、用户账务、套餐与发卡、路由监控、提示词管理、运营配置
│           └── services/
└── toolbox/                            # 桌面客户端（Windows & macOS）
    ├── Cargo.toml                      # 原生客户端工作区
    ├── crates/
    │   ├── toolbox-desktop/            # 原生窗口、画布、操作面板
    │   └── toolbox-core/               # 业务与共享本地模块
    ├── packaging/                      # Windows 和 macOS 安装包模板
    ├── package.json                    # 旧版客户端
    ├── src/                            # React + TypeScript + Vite 前端
    │   ├── shell/                      # 认证窗口、Tool Rail、侧边栏、额度中心、公告、更新、售后群、设置
    │   ├── tools/
    │   │   ├── registry.ts             # Ozon 工具注册表（未来扩展 Ozon 定价 / SEO 仅需注册新模块）
    │   │   └── ozon/                   # Ozon 一键详情图双栏工作台、高级模式方案确认、三栏看图精修室
    │   └── theme/                      # Gemini 启发式 Tonal Tokens 与 Motion 样式
    └── src-tauri/                      # Rust + Tauri v2.2.0 原生层
        ├── Cargo.toml
        ├── tauri.conf.json
        └── src/
            ├── lib.rs                  # 对外保留 toolbox-core 的凭据、数据库、缓存与导出接口
            ├── updater.rs              # Tauri v2 Ed25519 更新检测与安装桥接
            └── commands.rs             # #[tauri::command] IPC 命令注册
```

### 1.2 容器化开发与 CI/CD 拓扑

- **本地开发与集成测试（`docker-compose.yml`）**：
  - `postgres`: `postgres:17-alpine`，启用 `uuid-ossp` / `pgcrypto`，挂载初始化迁移。
  - `rustfs`: S3 兼容对象存储容器，启动后通过 `s3-init` 容器自动创建开发 Bucket，并配置 `ephemeral/` 前缀 7 天生命周期过期规则（`Expiration: Days=7`），用于全真验证预签名 PUT/GET 与 7 天清理逻辑。
  - `backend`: Go 1.27.3 容器，热重载或标准构建，连接内部网络 `postgres` 与 `rustfs`。
- **GitHub Actions 流水线**：
  - `ci.yml`：运行 Go 单元测试 + PostgreSQL/RustFS 容器集成测试、`ast-metrics` 代码复杂度与耦合度门禁、`cargo test` & `cargo clippy`、前端 TypeScript 校验与单测、`VERSION` 一致性校验；支持被 `release.yml` 复用调用。
  - `release.yml`：监听 `vX.Y.Z`（含 `-(alpha|beta|rc).N` 预发布）Tag，先执行版本校验与完整 CI 门禁，通过后并发构建 `linux-amd64`/`linux-arm64` 服务端压缩包、管理后台构建包及 Windows/macOS 客户端安装包，生成 `SHA256SUMS.txt` 并自动发布至 GitHub Release（预留阿里云 OSS `assets/releases/` 同步钩子）。

---

## 2. PostgreSQL 17 数据库表结构设计

### 2.1 核心实体关系图（ER Diagram）

```mermaid
erDiagram
    users ||--o{ user_sessions : has
    users ||--o{ quota_ledger : records
    users ||--o{ projects : owns
    users ||--o{ redemption_codes : redeems

    packages ||--o{ redemption_batches : defines
    redemption_batches ||--o{ redemption_codes : generates

    projects ||--o{ project_assets : contains
    projects ||--o{ project_sections : structures
    projects ||--o{ generation_runs : executes

    admins ||--o{ admin_audit_logs : writes
```

### 2.2 详细 DDL 规范（17 张核心表，基线见 `server/backend/migrations/000001_init.up.sql`）

#### A. 用户与多端会话（短信验证码与防爆破锁定由服务端内存 TTL Store / Lockout 托管）

```sql
CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone           VARCHAR(20) NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,                          -- Argon2id 哈希
    available_quota BIGINT NOT NULL DEFAULT 0 CHECK (available_quota >= 0),
    frozen_quota    BIGINT NOT NULL DEFAULT 0 CHECK (frozen_quota >= 0),
    total_generated BIGINT NOT NULL DEFAULT 0 CHECK (total_generated >= 0),
    status          VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 支持同一账号多台电脑同时登录
CREATE TABLE user_sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    refresh_token_hash CHAR(64) NOT NULL UNIQUE,            -- SHA256(refresh_token)
    device_id          VARCHAR(128) NOT NULL,
    platform           VARCHAR(16) NOT NULL CHECK (platform IN ('windows', 'macos')),
    app_version        VARCHAR(32) NOT NULL,
    last_seen_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at         TIMESTAMPTZ NOT NULL,
    revoked_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_user_sessions_user_active ON user_sessions(user_id) WHERE revoked_at IS NULL;
```

#### B. 商业化套餐（永久有效）、兑换码与账本

```sql
CREATE TABLE packages (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            VARCHAR(64) NOT NULL,
    display_price_cents INT NOT NULL CHECK (display_price_cents >= 0),
    quota_amount    BIGINT NOT NULL CHECK (quota_amount > 0),
    status          VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    sort_order      INT NOT NULL DEFAULT 0,
    remark          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE redemption_batches (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    package_id      UUID NOT NULL REFERENCES packages(id),
    batch_name      VARCHAR(100) NOT NULL,
    channel_tag     VARCHAR(64) NOT NULL DEFAULT 'taobao',
    total_count     INT NOT NULL CHECK (total_count > 0),
    code_expires_at TIMESTAMPTZ,                            -- 兑换码本身可兑换截止期；兑换入账后额度永久有效
    status          VARCHAR(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'voided')),
    created_by      UUID NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE redemption_codes (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id         UUID NOT NULL REFERENCES redemption_batches(id),
    code_hash        CHAR(64) NOT NULL UNIQUE,              -- HMAC-SHA256(normalized_code, server_secret)
    code_mask        VARCHAR(24) NOT NULL,                  -- 如 AB34-****-****-XY89
    status           VARCHAR(16) NOT NULL DEFAULT 'unused' CHECK (status IN ('unused', 'redeemed', 'voided')),
    redeemed_by      UUID REFERENCES users(id),
    redeemed_at      TIMESTAMPTZ,
    redeemed_device  VARCHAR(128),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_redemption_codes_batch ON redemption_codes(batch_id, status);

-- 不可篡改额度流水账本
CREATE TABLE quota_ledger (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id),
    idempotency_key  VARCHAR(128) NOT NULL UNIQUE,
    change_type      VARCHAR(24) NOT NULL CHECK (change_type IN ('redeem', 'reserve', 'deduct', 'release', 'admin_adjust')),
    delta_available  BIGINT NOT NULL,                       -- 对 available_quota 的变化量（可正可负）
    delta_frozen     BIGINT NOT NULL DEFAULT 0,             -- 对 frozen_quota 的变化量
    balance_after    BIGINT NOT NULL,
    frozen_after     BIGINT NOT NULL,
    ref_type         VARCHAR(32),                           -- 'redemption_code' / 'generation_run' / 'asset' / 'admin'
    ref_id           UUID,
    description      VARCHAR(255) NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_quota_ledger_user_time ON quota_ledger(user_id, created_at DESC);
CREATE INDEX idx_quota_ledger_ref ON quota_ledger(ref_id) WHERE ref_id IS NOT NULL;
```

#### C. Ozon 生图业务（含提示词私有列隔离与 7 天清理控制）

```sql
CREATE TABLE projects (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID NOT NULL REFERENCES users(id),
    name              VARCHAR(120) NOT NULL,
    ozon_product      JSONB NOT NULL DEFAULT '{}'::jsonb,   -- title, attributes, saleQuantity, composition
    ozon_references   JSONB NOT NULL DEFAULT '[]'::jsonb,   -- 用户手动标注的角色与 memberIds/locator
    user_direction    TEXT NOT NULL DEFAULT '',
    hero_count        INT NOT NULL DEFAULT 5 CHECK (hero_count BETWEEN 0 AND 10),
    detail_count      INT NOT NULL DEFAULT 0 CHECK (detail_count BETWEEN 0 AND 20),
    advanced_mode     BOOLEAN NOT NULL DEFAULT false,
    identity_hash     CHAR(64),                             -- 首图 SHA256，用于同款最近 5 次历史避重
    brief_cache       JSONB,                                -- 商品名称/品类/不确定项/ozonAnalysis（脱敏）
    reanalyze_count   INT NOT NULL DEFAULT 0 CHECK (reanalyze_count >= 0),
    cloned_from_id    UUID REFERENCES projects(id),
    expires_at        TIMESTAMPTZ NOT NULL,                 -- created_at + 7 days（控制只读锁定）
    deleted_at        TIMESTAMPTZ,                          -- 云端软删除（多端同步移除）
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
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
    editable_copy       TEXT NOT NULL DEFAULT '',           -- 俄语文案（高级模式可编辑）
    user_override_note  TEXT NOT NULL DEFAULT '',           -- 高级模式用户补充意图
    reference_asset_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
    display_spec        JSONB,                              -- 套装 OzonDisplay
    current_asset_id    UUID,                               -- 唯一生效版本真相源
    internal_prompt     JSONB,                              -- 【仅服务端】storyboardPrompt / dispatchedPrompt / referenceView，任何导出接口禁止查询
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
    object_key     TEXT NOT NULL UNIQUE,                    -- ephemeral/uploads/... 或 ephemeral/generated/...
    etag           VARCHAR(128) NOT NULL DEFAULT '',
    sha256         CHAR(64) NOT NULL DEFAULT '',
    mime_type      VARCHAR(64) NOT NULL,
    file_size      BIGINT NOT NULL,
    width          INT,
    height         INT,
    public_meta    JSONB NOT NULL DEFAULT '{}'::jsonb,      -- 脱敏溯源信息（角色/事实/参考图ID，绝无 Prompt）
    expires_at     TIMESTAMPTZ NOT NULL,                    -- created_at + 7 days
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_project_assets_project ON project_assets(project_id, kind, sort_order);

CREATE TABLE generation_runs (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id       UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id          UUID NOT NULL REFERENCES users(id),
    idempotency_key  VARCHAR(128) NOT NULL UNIQUE,
    run_type         VARCHAR(24) NOT NULL CHECK (run_type IN ('create', 'recompose', 'repaint', 'replay')),
    target_section_id UUID REFERENCES project_sections(id),
    priority         INT NOT NULL DEFAULT 0,
    status           VARCHAR(24) NOT NULL CHECK (status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS', 'COMPLETED', 'PARTIAL', 'FAILED', 'INTERRUPTED', 'CANCELED')),
    stage            VARCHAR(32) NOT NULL DEFAULT 'PREPARE',
    rule_version     INT NOT NULL DEFAULT 14,
    checkpoint       JSONB NOT NULL DEFAULT '{}'::jsonb,    -- 【仅服务端】规划/分镜/上游task状态/请求进度
    reserved_quota   INT NOT NULL DEFAULT 0,
    deducted_quota   INT NOT NULL DEFAULT 0,
    lease_token      UUID,
    lease_until      TIMESTAMPTZ,
    error_code       VARCHAR(64),
    error_message    TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_runs_project_created ON generation_runs(project_id, created_at DESC);
CREATE INDEX idx_runs_lease ON generation_runs(status, lease_until) WHERE status IN ('PENDING', 'RUNNING');
CREATE INDEX idx_runs_queue_pending ON generation_runs(priority DESC, created_at ASC, id ASC) WHERE status = 'PENDING' AND lease_token IS NULL;
CREATE INDEX idx_runs_user_active ON generation_runs(user_id) WHERE status IN ('PENDING', 'RUNNING', 'WAITING_INPUT', 'WAITING_PROMPTS');
CREATE INDEX idx_runs_section_active ON generation_runs(target_section_id) WHERE target_section_id IS NOT NULL AND status IN ('PENDING', 'RUNNING');
```

#### D. 提示词模板与多上游路由池

```sql
CREATE TABLE prompt_templates (
    key          VARCHAR(32) PRIMARY KEY,                   -- grounding, analysis, planning, direction, image, review, composition
    content      TEXT NOT NULL,
    default_content TEXT NOT NULL,
    version      INT NOT NULL DEFAULT 1,
    updated_by   UUID,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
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
    api_key_encrypted TEXT NOT NULL,                        -- AES-256-GCM 服务端密钥加密存储
    model_id          VARCHAR(128) NOT NULL,
    extra_config      JSONB NOT NULL DEFAULT '{}'::jsonb,   -- 如 imageModelSettings / structuredOutputMode
    priority          INT NOT NULL DEFAULT 10,              -- 数值越小优先级越高（主备层级）
    weight            INT NOT NULL DEFAULT 100 CHECK (weight > 0),
    max_concurrency   INT NOT NULL DEFAULT 10 CHECK (max_concurrency > 0),
    enabled           BOOLEAN NOT NULL DEFAULT true,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
```
> 注：熔断状态（`circuit_state` / `circuit_open_until`）与 24h P95/成功率统计由路由网关在内存中维护，不再高频落库。

#### E. 运营配置（公告 / 双端版本 / 售后微信群 / 管理员审计）

```sql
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
    version              VARCHAR(32) NOT NULL,              -- SemVer e.g. 1.0.0
    min_required_version VARCHAR(32) NOT NULL,
    is_force             BOOLEAN NOT NULL DEFAULT false,
    release_notes        TEXT NOT NULL,
    oss_object_key       TEXT NOT NULL,                     -- assets/releases/...（阿里云 OSS 长期目录）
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
    qr_object_key TEXT NOT NULL,                            -- assets/wechat-groups/...（OSS 长期目录）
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
```

---

## 3. 客户端本地 SQLite 数据库设计（Rust + Tauri，精简 2 表）

本地 SQLite 仅存放**非敏感业务缓存索引与 UI 偏好**（含按 `user_id` 作用域隔离的公告已读列表与加密降级令牌）；`Refresh Token` 优先写入操作系统安全钥匙串（Windows Credential Manager / macOS Keychain），退出登录或切换账号时仅清理/切换对应 `user_id` 视图，不交叉泄露历史记录。

```sql
-- 全局/用户偏好与轻量状态（主题、缓存/导出目录、已读公告 JSON、降级加密凭据 JSON）
CREATE TABLE local_settings (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

-- 本地文件缓存索引（零 S3 流量核心表）
CREATE TABLE cached_assets (
    asset_id         TEXT NOT NULL,
    user_id          TEXT NOT NULL,
    project_id       TEXT NOT NULL,
    sha256           TEXT NOT NULL,
    local_rel_path   TEXT NOT NULL,                         -- 相对用户可配置的 cache_dir
    thumb_rel_path   TEXT NOT NULL,                         -- 本地生成 320px 缩略图，列表毫秒级渲染
    file_size        INTEGER NOT NULL,
    mime_type        TEXT NOT NULL,
    cloud_expires_at INTEGER NOT NULL,
    downloaded_at    INTEGER NOT NULL,
    last_accessed_at INTEGER NOT NULL,
    PRIMARY KEY (asset_id, user_id)
);
CREATE INDEX idx_cached_assets_project ON cached_assets(user_id, project_id);
```

---

## 4. 核心后端引擎设计（Go 1.27.3）

### 4.1 两阶段可靠扣费与租约巡检恢复
1. **预占冻结（`Reserve`）**：提交生图任务时开启 PostgreSQL 事务，执行 `SELECT available_quota, frozen_quota FROM users WHERE id = $1 FOR UPDATE`。校验 `available_quota >= required`，扣减 `available_quota`、增加 `frozen_quota`，同时写入唯一 `idempotency_key = "reserve:" + runId` 的 `quota_ledger`。
2. **落盘确认扣费（`CommitAfterS3`）**：每张图仅在执行完 **上游成功返回字节流 → 图像解码与尺寸校验 → `PutObject` 上传 S3 并获得 ETag** 后，开启事务：写入 `project_assets`、更新 `project_sections.current_asset_id`、扣减 `frozen_quota -= 1`、`total_generated += 1`，写入 `change_type = 'deduct'` 流水（`idempotency_key = "deduct:" + runId + ":" + sectionId + ":" + attempt`）。
3. **失败释放（`Release`）**：上游报错、内容审核拒答、超时确认未生成或 S3 上传失败时，事务执行 `frozen_quota -= 1, available_quota += 1`，写入 `change_type = 'release'` 流水。
4. **租约巡检兜底（Lease Reconciler）**：后台每 30 秒扫描 `status IN ('PENDING', 'RUNNING') AND lease_until < now()` 的异常中断任务；对未决图片槽位若存在 `upstream_task_id` 则先查上游任务状态（已成图则补传 S3 并扣费，确定失败或无任务则释放冻结额度）。

### 4.2 提示词零泄露架构隔离
- **私有列与显式投影隔离**：组装后的 `dispatched_prompt` 仅存入 `project_sections.internal_prompt` 私有列，`checkpoint` 仅存在于 `generation_runs` 内部列；公开查询方法严格显式投影公共字段，绝不查询 `internal_prompt`。
- **白名单 DTO 序列化**：`clientapi` 与 `adminapi`（除管理员提示词管理外）严格定义独立的 Go Response Struct，不含任何 prompt 字段。
- **自动化安全测试门禁**：CI 集成测试中对 `GET /projects/:id`、`GET /runs/:id`、`POST /confirm-copy` 等全部客户端接口响应体执行关键字扫描断言，确保永不泄露系统规则片段。

### 4.3 多上游供应商自动路由与熔断器
- **支持协议（完整兼容 MxPage）**：
  - `llm_vision` 池：`openai_responses`、`openai_chat`、`anthropic_messages`、`gemini_native`（统一封装 JSON Schema 结构化输出与解析重试）。Live E2E 默认文本/视觉模型为 `gpt-6-luna`。
  - `image_gen` 池：`gemini_native`、`gemini_proxy`、`openai_images`（如 `gpt-image-2` 固定 `1152x1536` 3:4）、`evolink_tasks`（异步提交 + 轮询查询）。Live E2E 默认生图模型为 `gpt-image-2.5-flare`；发图前严格校验模型支持精确 3:4。
- **选路与熔断状态机**：
  - 按 `priority` 升序分桶；同优先级桶内过滤掉 `circuit_state == 'OPEN'`（且未过 `circuit_open_until`）与当前并发数已满 `max_concurrency` 的节点，按 `weight` 加权随机选中。
  - **异步防重复付费规则**：若向上游发起生图后在读取响应时发生网络超时，禁止直接向另一家供应商重试；先将槽位标为 `uncertain` 并持久化 `upstream_task_id`，后台轮询或用户点击“恢复结果”查询原任务；仅明确返回失败（如 429/5xx 未受理/内容拒答）时才立即自动切换至下一个健康通道。
  - **滑动窗口熔断**：基于近 60 秒且至少 10 次调用的 `provider_call_logs` 计算失败率，若 `>= 50%` 则置为 `OPEN` 熔断 60 秒；冷却到期进入 `HALF_OPEN`，允许 1 个探测请求通过后恢复 `CLOSED`。

### 4.4 Ozon Rule V13 引擎与纯 Go 图像处理
- **纯 Go 图像引擎（零 CGO 依赖，容器构建极简）**：
  - 使用标准库 `image` + `golang.org/x/image` + EXIF 方向库实现：EXIF 自动旋正、最大 `1600×1600` 等比缩放编码 PNG 并计算 `sha256`、根据 `referenceCrop` / `productReferenceCrop` / `memberReferenceCrops` 的 `[0..1]` 归一化坐标执行像素裁切（宽高 `< 32px` 丢弃）。
  - 校验生成图真实宽高与精确 3:4（`width * 4 == height * 3`），将 `width/height/ratio_valid` 写入 `project_assets`。
- **Ozon Rule V13 核心逻辑对齐清单**：
  - 售卖数量解析 `ResolveSaleQuantity`（专用输入 > 规格资料 > 原始标题，未知不默认 1 件）与文案数量强校验 `AssertOzonQuantityCopy`。
  - 套装规则 `ValidateOzonDisplay`（首张主图强制 `complete`、成员数量核对）、成员参考绑定校验与 `FreezeOzonMemberReferences`。
  - 首图 `identity_hash`（SHA256）自动检索同用户最近 5 个未删除完整分镜作为创意避重上下文。
  - 主图换构图 `SelectHeroRecomposition`（确保新构图与原图及前版在主体/版式/机位等维度至少存在两项实质差异，且保留已确认文案与商品身份）。
- **7 天只读校验**：所有编辑类接口（`recompose`、`repaint`、`replay`、`clone`、`analyze`）入口统一校验 `time.Now().After(project.ExpiresAt)`，超期返回 `403 PROJECT_READONLY_EXPIRED`。

### 4.5 对象存储抽象层（Aliyun OSS / RustFS）
- 通过 `aws-sdk-go-v2/service/s3` 统一对接：
  - 生产环境配置 `Aliyun OSS` S3 兼容端点（Virtual-Hosted Style）。
  - 开发与测试环境配置 `RustFS` 端点（`UsePathStyle = true`）。
- 前缀规范：
  - 7 天临时目录：`ephemeral/uploads/{user_id}/{project_id}/{asset_id}.{ext}` 与 `ephemeral/generated/{user_id}/{project_id}/{asset_id}.{ext}`。
  - 长期目录（阿里云 OSS，无生命周期过期）：`assets/releases/{platform}/{version}/{filename}` 与 `assets/wechat-groups/{group_id}/{uuid}.png`。
- 客户端直传/直下：签发 15 分钟有效期 `PresignedPutObject`（限定 `Content-Type` 与单文件 ≤ 20MB）和 `PresignedGetObject`。

---

## 5. 核心 API 契约设计

### 5.1 统一规范与错误码字典

- **通用请求头**：
  - `Authorization: Bearer <access_token>`（认证接口除外）
  - `X-Client-Version: 1.0.0`、`X-Client-Platform: windows-x86_64 | macos-aarch64 | macos-x86_64`（用于服务端强制更新拦截）
  - `Idempotency-Key: <uuid>`（所有变更额度、发图、兑换、写操作必传）
- **统一响应信封**：
  ```json
  {
    "code": "OK",
    "message": "success",
    "data": {},
    "requestId": "req_01J..."
  }
  ```
- **核心业务错误码**：
  - `CLIENT_UPGRADE_REQUIRED` (426)：客户端版本低于 `min_required_version`，必须强制升级
  - `SMS_RATE_LIMITED` (429)：短信发送过于频繁或超日限额
  - `ACCOUNT_LOCKED` (423)：密码或兑换码连续试错临时锁定
  - `ZERO_QUOTA_BLOCKED` (402)：可用额度为 0，不允许触发免费 AI 识别/规划
  - `QUOTA_INSUFFICIENT` (402)：可用额度小于本次预计生图张数
  - `REANALYZE_LIMIT_EXCEEDED` (403)：单作品免费重新识别已达上限（3 次）
  - `PROJECT_READONLY_EXPIRED` (403)：作品已超过 7 天云端保留期，转为只读不可编辑
  - `ASSET_EXPIRED_FROM_CLOUD` (410)：S3 文件已过 7 天自动清理期，无法生成预签名下载链接
  - `REDEEM_INVALID_OR_USED` (400)：兑换码无效、已使用或已过期作废

### 5.2 客户端接口列表（`/api/v1`）

> 严格声明：整个 `/api/v1` 不存在任何购买/支付接口，也不在任何响应字段返回系统提示词或组装后 Prompt。

| 模块 | Method & Path | 核心请求 / 响应说明 |
| :--- | :--- | :--- |
| **认证** | `POST /api/v1/auth/sms/send` | 入参 `{ phone, purpose }`；调用阿里云 SMS，60s 冷却与频控校验 |
| | `POST /api/v1/auth/register` | 入参 `{ phone, smsCode, password, deviceId, platform }`；返回 token 对与用户信息（初始额度 0） |
| | `POST /api/v1/auth/login` | 入参 `{ phone, password, deviceId, platform }`；支持多端同时在线 |
| | `POST /api/v1/auth/refresh` | 入参 `{ refreshToken }`；滚动换发新令牌对 |
| | `POST /api/v1/auth/password/reset` | 入参 `{ phone, smsCode, newPassword }`；重置并吊销全部设备会话 |
| | `POST /api/v1/auth/password/change` | 入参 `{ oldPassword, newPassword }`（需登录） |
| | `POST /api/v1/auth/logout` | 吊销当前设备 Refresh Token |
| **额度与兑换** | `GET /api/v1/quota/summary` | 返回 `{ availableQuota, frozenQuota, totalGenerated }` |
| | `POST /api/v1/quota/redeem` | 入参 `{ code }`（带 `Idempotency-Key`）；返回 `{ packageName, addedQuota, availableQuota }` |
| | `GET /api/v1/quota/ledger` | 分页返回账本流水（时间、类型、变化量、关联作品名与图序、余额） |
| **作品与资源** | `POST /api/v1/projects` | 创建单商品 Ozon 项目 `{ name, ozonProduct, heroCount, detailCount, advancedMode, userDirection }` |
| | `GET /api/v1/projects` | 分页返回未软删除作品列表（含 `expiresAt`、封面资产 ID、状态） |
| | `GET /api/v1/projects/:id` | 返回作品详情、脱敏 `sections`、资产列表与 7 天有效期状态（含是否只读） |
| | `PATCH /api/v1/projects/:id` | 更新商品资料、`ozonReferences`、配置（7 天内且未锁定运行可改） |
| | `DELETE /api/v1/projects/:id` | 云端软删除作品（多端同步生效，保留账单流水） |
| | `POST /api/v1/projects/:id/assets/presign-upload` | 入参 `{ fileName, mimeType, fileSize, kind }`；返回 S3 Presigned PUT URL 与 `assetId` |
| | `POST /api/v1/projects/:id/assets/confirm` | 确认图片已直传 S3，服务端校验文件并计算 `sha256`（首图设为身份锚点） |
| | `GET /api/v1/assets/:assetId/download-url` | 鉴权并校验未超 7 天后返回 15 分钟有效 Presigned GET URL（超期返回 `410`） |
| **Ozon 工作流** | `POST /api/v1/projects/:id/analyze` | 触发免费 AI 商品识别（校验可用额度 ≥ 1 且重新识别 ≤ 3 次） |
| | `POST /api/v1/projects/:id/runs` | 发起整套生图，冻结 `heroCount + detailCount` 额度；按 `advancedMode` 决定直出或暂停确认 |
| | `GET /api/v1/projects/:id/runs/:runId` | 查询任务进度、每张图状态、脱敏失败原因与当前可下载结果 |
| | `GET /api/v1/projects/:id/runs/:runId/events` | SSE 实时推送：阶段变更、单图落盘就绪（附预签名 URL）、单图失败（提示未扣费） |
| | `POST /api/v1/runs/:runId/answers` | 处理 `WAITING_INPUT` 补问 `{ answer }` 或 `{ skip: true }` |
| | `POST /api/v1/runs/:runId/confirm-copy` | 【高级模式】提交脱敏俄语文案确认与微调备注 `[{ sectionId, editableCopy, userOverrideNote }]`，服务端重拼 Prompt 后开始生图 |
| | `POST /api/v1/runs/:runId/cancel` | 停止未发出的生图请求并释放对应冻结额度 |
| | `POST /api/v1/runs/:runId/resume` | 恢复中断/部分完成任务或查询不确定上游状态 |
| | `POST /api/v1/sections/:sectionId/recompose` | 主图换构图重新生成（7 天内有效，冻结并落盘扣 1 额度） |
| | `POST /api/v1/sections/:sectionId/repaint` | 单图按要求局部修改 `{ instruction }`（7 天内有效，落盘扣 1 额度） |
| | `POST /api/v1/sections/:sectionId/replay` | 单图按原方案重新生成（7 天内有效，落盘扣 1 额度） |
| | `PATCH /api/v1/sections/:sectionId/versions/:assetId/activate` | 切换历史生效版本（免费） |
| | `POST /api/v1/projects/:id/clone` | 7 天内「再生成一套」，复制原图引用与资料新建项目并启用 SHA256 避重 |
| **运营与更新** | `GET /api/v1/announcements` | 返回当前生效公告列表 |
| | `GET /api/v1/support-groups` | 返回已启用的售后微信群列表与阿里云 OSS 长期二维码地址 |
| | `GET /api/v1/app/update/:platform/:currentVersion` | 兼容 Tauri v2 Updater JSON 格式返回（含 `version`、`notes`、`url`、`signature` 及自定义 `isForce` 字段） |

### 5.3 管理后台接口概要（`/admin/api/v1`）

- **认证与概览**：`POST /admin/api/v1/auth/login`、`GET /admin/api/v1/dashboard/stats`
- **用户与账务**：`GET /admin/api/v1/users`、`PATCH /admin/api/v1/users/:id/status`、`POST /admin/api/v1/users/:id/quota-adjust`、`GET /admin/api/v1/quota-ledger`
- **套餐与兑换码**：`CRUD /admin/api/v1/packages`、`POST /admin/api/v1/redemption-batches`、`GET /admin/api/v1/redemption-batches/:id/export`（一次性导出 CSV）、`POST /admin/api/v1/redemption-batches/:id/void`、`POST /admin/api/v1/redemption-codes/:id/void`
- **任务与路由监控**：`GET /admin/api/v1/runs`、`POST /admin/api/v1/runs/:id/reconcile`、`CRUD /admin/api/v1/providers`、`POST /admin/api/v1/providers/:id/circuit-reset`
- **提示词安全管理**：`GET /admin/api/v1/prompts`、`PUT /admin/api/v1/prompts/:key`、`POST /admin/api/v1/prompts/:key/reset`、`POST /admin/api/v1/prompts/preview`
- **运营管理**：`CRUD /admin/api/v1/announcements`、`CRUD /admin/api/v1/releases`、`CRUD /admin/api/v1/support-groups`、`POST /admin/api/v1/support-groups/upload-qr`、`GET /admin/api/v1/audit-logs`

---

## 6. 桌面客户端（Rust + Tauri v2.2.0）核心模块与 IPC 契约

### 6.1 核心 Rust IPC 命令清单（`#[tauri::command]`）

| 命令名称 | 职责与数据流 |
| :--- | :--- |
| `auth_save_tokens` / `auth_load_tokens` / `auth_clear_tokens` | 通过 `keyring` crate 将 Refresh Token 安全写入/读取自 Windows Credential Manager 或 macOS Keychain |
| `local_settings_get` / `local_settings_set` | 读写 SQLite `local_settings`（主题、窗口尺寸、缓存目录、导出目录） |
| `cache_store_from_url` | 接收服务端返回的 `asset_id` 与 Presigned GET URL，使用 Rust `reqwest` 流式下载至本地缓存目录、生成 320px 缩略图、校验 SHA256 后写入 `cached_assets` |
| `cache_resolve_asset` | 优先查询 SQLite `cached_assets`：命中且文件存在直接返回本地自定义协议/资产路径；未命中返回 `miss` 通知前端按需向服务端拉取（若仍在 7 天内） |
| `cache_get_stats` / `cache_change_dir` / `cache_cleanup` | 统计缓存总字节数；迁移缓存文件至新目录（如 D 盘）；按“7天内可重下”或“全部”清理缓存并返回释放空间 |
| `project_mirror_upsert` / `project_mirror_list` / `project_mirror_delete` | 按 `user_id` 维护本地 SQLite 作品镜像，保证冷启动与云端软删除多端同步 |
| `export_project_images` | 从本地缓存读取（缺失且未过 7 天时自动补拉）并导出到指定目录或 ZIP，自动建立 `00-商品卡图片/` 与 `01-富文本详情图/` 子目录及脱敏信息清单 |
| `announcement_mark_read` / `announcement_list_read` | 管理本地公告已读表 `read_announcements` |
| `updater_check_and_install` | 桥接 `tauri-plugin-updater`，校验阿里云 OSS 更新源与 Ed25519 签名，推送下载进度并执行重启升级 |

### 6.2 前端工具模块注册表（`src/tools/registry.ts`）

为满足未来向「Ozon 利润定价计算器」「俄语 SEO 助手」等工具扩展，Shell 与 Tool 解耦：

```typescript
export interface ToolboxModule {
  id: string;                     // e.g., "ozon-detail-studio"
  name: string;
  icon: string;
  status: "active" | "coming_soon";
  baseRoute: string;
  renderSidebar?: () => ReactNode;
}
```
首期仅注册 `ozon-detail-studio`（`status: "active"`），以及 `ozon-pricing` / `ozon-listing-seo`（`status: "coming_soon"` 占位预告）。未来新增工具只需在 `src/tools/` 下新建独立目录并注册到 `registry.ts`，Shell 层的认证、额度钱包、更新、公告与售后群直接复用。

---

## 7. TDD 测试策略、质量门禁与分步实施计划

### 7.1 TDD 与自动化质量门禁（对齐 `AGENTS.md`）

1. **后端 TDD（Go + Docker Compose PostgreSQL 17 & RustFS）**：
   - 领域规则先写测试后写实现：Ozon 数量解析与文案校验、两阶段扣费冻结/落盘/并发争用测试、提示词响应零泄露断言测试、多上游熔断与不确定任务防重测试、S3 预签名与 7 天超期只读拦截测试。
2. **客户端 TDD（Rust + Vitest + 浏览器视觉验收）**：
   - Rust 单元/集成测试覆盖 SQLite 迁移、缓存命中与目录迁移、ZIP 导出目录结构。
   - 前端组件使用 Vitest 测试状态流转；每个界面完成后在真实浏览器 / Tauri WebView 中进行浅/深双主题、Windows/macOS 标题栏与 `1200×760` 边界视觉验收。
3. **静态度量门禁**：CI 自动运行 `ast-metrics` 检查 Go/Rust/TS 圈复杂度与模块耦合度，控制函数单职责、低嵌套。

### 7.2 建议工程实施阶段划分（待您确认后启动）

| 阶段 | 交付目标 |
| :--- | :--- |
| **Stage 1 · 基础底座与容器环境** | `docker-compose.yml`（PG17 + RustFS + Go 骨架）、PG 全量 Migration、S3 适配器、基础 CI 与 `ast-metrics` 配置 |
| **Stage 2 · 认证与商业化计费闭环** | 阿里云短信集成、注册/多端密码登录、永久套餐、兑换码生成/导出/核销、两阶段扣费账本与全套单测 |
| **Stage 3 · Ozon V13 引擎与多上游路由** | 提示词安全表与默认模板初始化、多协议上游路由与熔断器、纯 Go 图像处理、Ozon 分析/规划/分镜/直出/高级模式与精修接口 |
| **Stage 4 · 运营后台（Ant Design Pro）** | 管理后台全部页面落地（看板、用户调账、发卡导出、路由健康监控、提示词管理、公告/版本/售后微信群管理） |
| **Stage 5 · 熊掌柜桌面端（Tauri v2）** | Rust SQLite/Keyring/缓存/导出/更新器、Gemini 风格 GUI 全页面开发与双主题视觉验收 |
| **Stage 6 · 端云联调与双端打包验证** | 端云全链路联调（含真实 AI 上游、阿里云短信与 OSS、占位二维码售后群测试）与 Windows/macOS 安装包构建验收（自动发版流水线暂缓启用） |
