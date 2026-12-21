# 熊掌柜Ozon工具箱 — 版本管理与发版规范

> 适用于 Go 服务端、React 管理后台、原生 GPUI 桌面客户端和旧版 Tauri 客户端。
> **版本基准**：SemVer 2.0.0（Monorepo 统一锁步版本 / Lockstep Versioning）

---

## 原生 GPUI 预览与更新

[GPUI Desktop](../.github/workflows/gpui.yml) 由 `feature/gpui-*` 分支推送、关联路径的拉取请求或手动操作触发。三个目标使用同一 `VERSION`，预览打包接受 `X.Y.Z`。每个目标归档完整安装文件和 `<platform>-SHA256SUMS`。此工作流仅有仓库内容读取权限，不创建 GitHub Release，不登记线上更新。下文的标签发布流程继续对应已有 Tauri 分发渠道。

服务端应用 [000002](../server/backend/migrations/000002_gpui_release_channels.up.sql) 后支持 `gpui-windows-x86_64`、`gpui-macos-aarch64` 和 `gpui-macos-x86_64`。原生客户端通过 `/api/v1/app/update/gpui-<platform>/<version>` 查询。管理后台的对象键前缀为 `assets/releases/gpui-<platform>/<version>/`。原生 Windows 更新上传 NSIS 安装器，macOS 更新上传对应架构的 PKG。MSI、DMG 和应用归档独立分发。MSI 安装目录内的 `managed-msi.txt` 标识全机安装，更新对话框仅提示使用新版 MSI。已有原生发布记录时数据库拒绝直接回退到旧平台约束。

### 正式签名条件

| 配置项 | 用途 |
| --- | --- |
| `TOOLBOX_UPDATE_PUBLIC_KEY` | 编译客户端时注入，值为完整 Minisign 公钥文件的 Base64。预览工作流读取同名仓库变量。未配置时客户端拒绝安装在线更新 |
| `TOOLBOX_MINISIGN_KEY_FILE` | 签名环境中受保护的 Minisign 私钥文件路径。打包脚本为更新安装器写入 `.sig`，内容为完整签名文件的 Base64 |
| `TOOLBOX_WINDOWS_CERT_SHA1` | Windows 证书存储区中的代码签名证书指纹，使用 `signtool` 签名并检查应用与安装器 |
| `TOOLBOX_APPLE_APP_IDENTITY`、`TOOLBOX_APPLE_INSTALLER_IDENTITY` | Developer ID Application 与 Developer ID Installer 身份 |
| `TOOLBOX_NOTARY_PROFILE` | `notarytool` 使用的钥匙串配置，供应用、DMG 和 PKG 公证及装订 |

Minisign 可信注释为 `toolbox-desktop <platform> <version>`，平台值为不含 `gpui-` 前缀的架构名。先完成平台签名和公证，再对最终安装器签名。版本、平台、文件内容或签名不匹配时保留现有应用。

预览 CI 不提供正式签名私钥。正式分发须核验旧版安装目录、登录凭据、缓存、升级与回退。独立渠道通过验收前不得将原生安装器登记到旧端更新地址或提高旧端最低版本。

## 1. 为什么采用 Monorepo 统一锁步版本

本仓库同时包含服务端 API（`server/backend`）、管理后台（`server/admin`）与跨平台桌面客户端（`toolbox`）。服务端通过 `X-Client-Version` 校验客户端最低兼容版本，客户端与服务端通过统一发版协同演进。因此全仓采用**统一锁步版本策略（Lockstep Versioning）**：

- 每次发版对客户端、服务端、管理后台分配同一个版本号 `X.Y.Z`。
- 只要发版，GitHub Actions 统一产出服务端二进制、管理后台构建包与桌面端双端安装包，并附带 `SHA256SUMS.txt` 发布至同一个 GitHub Release。

---

## 2. 版本号与 Git Tag 格式规范

### 2.1 合法版本号（SemVer 2.0.0 子集）

```text
^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-(alpha|beta|rc)\.[1-9]\d*)?$
```

- **正式版**：`MAJOR.MINOR.PATCH`（如 `1.0.0`、`1.2.3`）
- **预发布版**：`MAJOR.MINOR.PATCH-(alpha|beta|rc).N`，其中 `N >= 1`（如 `1.1.0-alpha.1`、`1.1.0-beta.2`、`1.1.0-rc.1`）

### 2.2 合法 Git Tag

```text
^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-(alpha|beta|rc)\.[1-9]\d*)?$
```

- 必须以小写 `v` 开头，且去掉 `v` 后必须与仓库根目录 `VERSION` 完全一致。
- **禁止格式**：前导零（`01.0.0`）、两位版本号（`1.0`）、预发布序号从 0 开始（`1.0.0-rc.0`）、非约定预发布标识（`1.0.0-dev.1`）、构建元数据后缀（`1.0.0+build1`）。

---

## 3. 版本递增规则与预发布生命周期

### 3.1 递增判定（结合 Conventional Commits）

| 版本位 | 触发条件 | 示例 Commit |
| :--- | :--- | :--- |
| **MAJOR (`X`)** | 不兼容的 API 契约变更、客户端最低协议破坏性升级、或重大架构跨代发布 | `feat!: ...` 或包含 `BREAKING CHANGE:` |
| **MINOR (`Y`)** | 向下兼容的新功能上线（新工作台能力、新接口、管理后台新模块） | `feat(ozon): ...` |
| **PATCH (`Z`)** | 向下兼容的 Bug 修复、性能优化、安全加固、依赖修复、CI/构建修复 | `fix(toolbox): ...`、`perf:`、`refactor:` |

> `0.y.z` 阶段允许次版本引入调整；进入 `1.0.0` 及以上后严格遵循上表。

### 3.2 预发布生命周期

```text
vX.Y.Z-alpha.1  ──▶  vX.Y.Z-beta.1  ──▶  vX.Y.Z-rc.1  ──▶  vX.Y.Z (正式版)
  内部联调/冒烟        灰度/内测验证        发版冻结候选       全量正式发布
```

- GitHub Release 自动识别预发布 Tag：`-alpha.*` / `-beta.*` / `-rc.*` 自动标记为 **Pre-release**（`--prerelease --latest=false`）；正式 Tag 自动标记为 **Latest**（`--latest`）。
- **服务端版本门禁注意**：`server/backend/internal/domain/semver.go` 中的 `CompareSemVer` 会剥离 `-` 后缀仅比较 `MAJOR.MINOR.PATCH`（例如 `1.2.0-rc.1` 会被视为等于 `1.2.0`）。因此在管理后台配置 `min_required_version` 时，**必须只填写正式版版本号 `X.Y.Z`**，禁止填写预发布号。

---

## 4. 单一真源（Single Source of Truth）与同步机制

仓库根目录 [`VERSION`](../VERSION) 是全仓唯一版本源。以下文件中的项目版本须保持一致。

1. [`VERSION`](../VERSION)
2. [`toolbox/package.json`](../toolbox/package.json)
3. [`toolbox/src-tauri/Cargo.toml`](../toolbox/src-tauri/Cargo.toml)（仅 `[package]` 下的 `version`）
4. [`toolbox/src-tauri/tauri.conf.json`](../toolbox/src-tauri/tauri.conf.json)
5. [`server/admin/package.json`](../server/admin/package.json)
6. [`toolbox/Cargo.toml`](../toolbox/Cargo.toml) 的 `workspace.package.version`
7. [`toolbox/Cargo.lock`](../toolbox/Cargo.lock) 内的 `toolbox-core` 和 `toolbox-desktop`

### 4.1 自动化脚本 [`scripts/version.mjs`](../scripts/version.mjs) 与 [`scripts/auto-version.mjs`](../scripts/auto-version.mjs)

- **查看当前版本**：
  ```bash
  node scripts/version.mjs print
  ```
- **校验一致性（CI 与发版门禁自动执行）**：
  ```bash
  node scripts/version.mjs check
  node scripts/version.mjs check --tag v1.0.0
  ```
- **一键升级全部 5 处版本号**：
  ```bash
  node scripts/version.mjs set 1.1.0
  ```
- **预览自动递增计划（基于自上一个 `v*.*.*` Tag 以来的提交）**：
  ```bash
  node scripts/auto-version.mjs plan --format text
  ```

### 4.2 编译期自动注入（无需手工改动源码）

- **Go 服务端（`server/backend`）**：通过 `internal/version` 包在构建时由 `-ldflags` 注入 `Version`、`Commit`、`BuildTime`：
  - 支持 `./ozon-server --version` / `-version` / `version` 直接输出版本信息并退出。
  - 启动日志打印 `version=<ver>`，且 `GET /healthz` 返回体包含 `"version"` 字段。
  - [`server/backend/Dockerfile`](../server/backend/Dockerfile) 支持 `APP_VERSION` / `APP_COMMIT` / `APP_BUILD_TIME` 构建参数。
- **桌面客户端前端（`toolbox`）**：[`toolbox/vite.config.ts`](../toolbox/vite.config.ts) 与 [`toolbox/vitest.config.ts`](../toolbox/vitest.config.ts) 在构建/测试时自动读取 `toolbox/package.json` 的 `version` 注入 `__APP_VERSION__`，驱动请求头 `X-Client-Version` 及界面版本展示。

---

## 5. 标准发版流程（SOP）

### 5.1 推送 `main` 自动发版（默认推荐）

推送到 `main` 分支后，[`.github/workflows/auto-release.yml`](../.github/workflows/auto-release.yml) 会自动执行版本分析与全平台发版：

1. **版本分析（`plan-release`）**：运行 `node scripts/auto-version.mjs plan`，对比 `HEAD` 与上一个已合入 `v*.*.*` Tag 之间的提交记录：
   - 存在 `BREAKING CHANGE:` / `BREAKING-CHANGE:` 或 `type!:` → 递增 **MAJOR**（`X+1.0.0`）
   - 存在 `feat:` / `feat(...):` → 递增 **MINOR**（`X.Y+1.0`）
   - 存在 `fix:` / `perf:` / `refactor:` → 递增 **PATCH**（`X.Y.Z+1`）
   - 仅存在 `docs:` / `style:` / `test:` / `chore:` / `ci:` / `build:` 等提交，或 `HEAD` 为 `chore(release):` / 包含 `[skip release]` → **跳过自动发版**。
2. **CI 门禁（`ci`）**：复用 [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) 执行全量测试与质量门禁。
3. **版本提交与打 Tag（`tag-release`）**：
   - 使用 `concurrency: auto-release-main`（`cancel-in-progress: false`）与推送前 `origin/main` SHA 原子校验防止并发覆盖。
   - 调用 `node scripts/version.mjs set <next>` 同步全部 5 个清单文件，以 `github-actions[bot]` 提交 `chore(release): bump version to vX.Y.Z`，并原子推送 `main` 与带附注 Tag `vX.Y.Z`。
4. **免 PAT 全平台发版（`release`）**：由于默认 `GITHUB_TOKEN` 推送 Tag 不会触发其他 `on: push.tags` 工作流，`auto-release.yml` 直接通过 `workflow_call` 调用 [`.github/workflows/release.yml`](../.github/workflows/release.yml)（传入新打出的 `vX.Y.Z` Tag 与 `skip_ci: true`），在不重复跑 CI 的前提下完成 `build-server` / `build-admin` / `build-toolbox` 全平台构建与 GitHub Release 发布。
   - `chore(release): bump version to vX.Y.Z` 提交本身会被 `isReleaseCommit` 识别并跳过，从而彻底避免循环触发。

### 5.2 如何跳过自动发版

- **仅提交文档/测试/杂项/CI**：使用 `docs:`、`style:`、`test:`、`chore:`、`ci:` 等非发布型前缀提交，不会触发发版。
- **包含功能或修复提交但暂不发版**：在 `HEAD` 提交标题或正文中加入 `[skip release]`（或 `[release skip]`），本次推送将跳过自动发版。注意：被标记 `[skip release]` 的单条提交在计算 Bump 位时也会被忽略，直到后续出现新的可发版提交为止。

### 5.3 手动发版与预发布流程（`v*.*.*` Tag）

当需要发布预发布版（`-alpha.N` / `-beta.N` / `-rc.N`）或精确控制版本号时，沿用手动 Tag 发版（无需依赖自动发版）：

1. 确保 `main` 分支工作区干净，且最新提交已通过 CI。
2. 在 `main` 上执行版本升级并提交（提交前缀 `chore(release):` 会自动跳过 `auto-release.yml`，不会重复触发）：
   ```bash
   node scripts/version.mjs set 1.1.0-rc.1
   node scripts/version.mjs check
   git add VERSION toolbox/Cargo.toml toolbox/Cargo.lock toolbox/package.json toolbox/src-tauri/Cargo.toml toolbox/src-tauri/tauri.conf.json server/admin/package.json
   git commit -m "chore(release): bump version to v1.1.0-rc.1"
   git push origin main
   ```
3. 创建带附注的 Git Tag 并推送，直接触发 [`.github/workflows/release.yml`](../.github/workflows/release.yml)：
   ```bash
   git tag -a v1.1.0-rc.1 -m "Release v1.1.0-rc.1"
   git push origin v1.1.0-rc.1
   ```
4. `release.yml` 自动执行 `verify-version` → `ci` → `build-server` & `build-admin` & `build-toolbox` → `publish-release`（汇总生成 `SHA256SUMS.txt`，自动创建/更新 GitHub Release 并生成变更日志 [`.github/release.yml`](../.github/release.yml)）。

### 5.4 补丁与紧急修复（Hotfix）规则

- **严禁移动或覆写已发布的正式版 Tag**（如已存在 `v1.1.0`，禁止删改重打）。
- 所有修复必须递增 `PATCH` 位（如 `v1.1.1`），按自动或手动流程重新提交流水线发布。
- 如因 CI/网络抖动导致同一 Tag 尚未完成全部资产上传，可直接在 GitHub Actions 重跑对应 Workflow（`publish-release` 使用 `--clobber` 幂等覆盖）。

### 5.5 演练（Dry Run）

通过 GitHub Actions 手动触发 `Release` 工作流并勾选 `dry_run: true`，可执行完整的版本校验、CI 门禁与全平台构建验证，但跳过发布 GitHub Release（`upload_to_s3` 开关默认 `false`）。

---

## 6. Release 产物清单与命名规范

由于桌面端 `productName` 为中文（`熊掌柜Ozon工具箱`），[`scripts/stage-release-assets.mjs`](../scripts/stage-release-assets.mjs) 会在上传前统一将安装包重命名为全 ASCII 文件名，确保跨平台下载 URL 与校验和脚本稳定可靠。

| 平台/组件 | GitHub Release 文件名 | 说明 |
| :--- | :--- | :--- |
| **服务端 (Linux amd64)** | `ozon-server-<ver>-linux-amd64.tar.gz` | 内含静态编译 `ozon-server` 二进制与 `migrations/` 目录 |
| **服务端 (Linux arm64)** | `ozon-server-<ver>-linux-arm64.tar.gz` | 内含静态编译 `ozon-server` 二进制与 `migrations/` 目录 |
| **管理后台 (Web 静态资源)** | `ozon-admin-<ver>-web.tar.gz` | `server/admin/dist/` 生产构建产物 |
| **客户端 (Windows x64 NSIS)** | `ozon-toolbox-<ver>-windows-x86_64-setup.exe` | 桌面端 Windows 安装包（正式版 & 预发布版均构建） |
| **客户端 (Windows x64 MSI)** | `ozon-toolbox-<ver>-windows-x86_64.msi` | **仅正式版构建**（WiX MSI `ProductVersion` 不支持 SemVer 预发布后缀） |
| **客户端 (macOS Apple Silicon)** | `ozon-toolbox-<ver>-macos-aarch64.dmg` | macOS ARM64 磁盘映像安装包 |
| **客户端 (macOS Intel)** | `ozon-toolbox-<ver>-macos-x86_64.dmg` | macOS x64 磁盘映像安装包 |
| **自动更新包与签名** | `*.exe.sig` / `*.msi.sig` / `*.app.tar.gz` / `*.app.tar.gz.sig` | 当配置 `TAURI_SIGNING_PRIVATE_KEY` Secret 时生成 |
| **完整性校验** | `SHA256SUMS.txt` | 所有已发布资产按文件名排序的 SHA-256 校验和 |

---

## 7. GitHub Actions Secrets / Variables 与 RustFS 对象存储同步

在仓库 **Settings → Secrets and variables → Actions** 中可配置以下变量与密钥（均支持缺失时优雅降级，不会阻塞基础发版）：

| 类型 | 名称 | 必填 | 用途说明 |
| :--- | :--- | :--- | :--- |
| **Variable** | `VITE_API_BASE_URL` | 否 | 桌面客户端生产 API 域名，默认 `https://ecommercialbox.xzg.info` |
| **Secret** | `TAURI_SIGNING_PRIVATE_KEY` | 否 | Tauri Ed25519 更新签名私钥；配置后生成 `.sig` / `.app.tar.gz` 更新产物，未配置时自动降级为无签名构建 |
| **Secret** | `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` | 否 | `TAURI_SIGNING_PRIVATE_KEY` 对应的私钥密码（如有） |
| **Variable** | `ENABLE_S3_RELEASE_SYNC` | 否 | 设为 `true` 时，在 `publish-release` 阶段自动将客户端安装包同步上传至自建 RustFS（`workflow_dispatch` 也可单独勾选 `upload_to_s3`） |
| **Secret** | `S3_ENDPOINT` | 同步时必填 | 自建 RustFS 服务端点（如 `https://oss.xzg.info`） |
| **Secret** | `S3_BUCKET` | 同步时必填 | RustFS 存储桶名称（如 `e-commercial-box`） |
| **Secret** | `S3_ACCESS_KEY` | 同步时必填 | RustFS Access Key |
| **Secret** | `S3_SECRET_KEY` | 同步时必填 | RustFS Secret Key |
| **Secret** | `S3_REGION` | 否 | S3 Region，默认 `us-east-1` |

- 当开启同步（`upload_to_s3 == true` 或 `vars.ENABLE_S3_RELEASE_SYNC == 'true'`）且 S3 Secrets 完整时，[`.github/workflows/release.yml`](../.github/workflows/release.yml) 会使用 Path-Style S3 将 `windows-x86_64`、`macos-aarch64`、`macos-x86_64` 客户端安装包及签名产物上传至：
  ```text
  assets/releases/{platform}/{version}/{filename}
  ```
- 若未开启同步或任一必填 S3 Secret 缺失，流水线会打印提示并自动跳过上传，不影响 GitHub Release 发布。
