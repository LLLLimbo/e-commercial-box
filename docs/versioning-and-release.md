# 熊掌柜Ozon工具箱 — 版本管理与发版规范

> **适用范围**：`e-commercial-box` Monorepo 全仓（Go 服务端、React 管理后台、Rust/Tauri 桌面客户端）  
> **版本基准**：SemVer 2.0.0（Monorepo 统一锁步版本 / Lockstep Versioning）

---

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

仓库根目录 [`VERSION`](../VERSION) 为全仓唯一版本真源。以下 4 个清单文件必须始终与 `VERSION` 保持完全一致：

1. [`VERSION`](../VERSION)
2. [`toolbox/package.json`](../toolbox/package.json)
3. [`toolbox/src-tauri/Cargo.toml`](../toolbox/src-tauri/Cargo.toml)（仅 `[package]` 下的 `version`）
4. [`toolbox/src-tauri/tauri.conf.json`](../toolbox/src-tauri/tauri.conf.json)
5. [`server/admin/package.json`](../server/admin/package.json)

### 4.1 自动化脚本 [`scripts/version.mjs`](../scripts/version.mjs)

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

### 4.2 编译期自动注入（无需手工改动源码）

- **Go 服务端（`server/backend`）**：通过 `internal/version` 包在构建时由 `-ldflags` 注入 `Version`、`Commit`、`BuildTime`：
  - 支持 `./ozon-server --version` / `-version` / `version` 直接输出版本信息并退出。
  - 启动日志打印 `version=<ver>`，且 `GET /healthz` 返回体包含 `"version"` 字段。
  - [`server/backend/Dockerfile`](../server/backend/Dockerfile) 支持 `APP_VERSION` / `APP_COMMIT` / `APP_BUILD_TIME` 构建参数。
- **桌面客户端前端（`toolbox`）**：[`toolbox/vite.config.ts`](../toolbox/vite.config.ts) 与 [`toolbox/vitest.config.ts`](../toolbox/vitest.config.ts) 在构建/测试时自动读取 `toolbox/package.json` 的 `version` 注入 `__APP_VERSION__`，驱动请求头 `X-Client-Version` 及界面版本展示。

---

## 5. 标准发版流程（SOP）

### 5.1 常规发版

1. 确保 `main` 分支工作区干净，且最新提交已通过 CI。
2. 在 `main` 上执行版本升级并提交：
   ```bash
   node scripts/version.mjs set 1.1.0
   node scripts/version.mjs check
   git add VERSION toolbox/package.json toolbox/src-tauri/Cargo.toml toolbox/src-tauri/tauri.conf.json server/admin/package.json
   git commit -m "chore(release): bump version to v1.1.0"
   git push origin main
   ```
3. 创建带附注的 Git Tag 并推送，触发 `.github/workflows/release.yml`：
   ```bash
   git tag -a v1.1.0 -m "Release v1.1.0"
   git push origin v1.1.0
   ```
4. GitHub Actions 自动执行：
   - `verify-version`：校验 Tag 合法性及与 `VERSION` 和 4 个清单的一致性。
   - `ci`：完整复用 `.github/workflows/ci.yml`（Go 单测与 PG17/RustFS 集成测试、`ast-metrics`、`cargo test`/`clippy`、前端 `tsc`/单测/构建、发版脚本单测）。
   - `build-server` & `build-admin` & `build-toolbox`：**仅在 `ci` 全部通过后并发构建**。
   - `publish-release`：汇总产物生成 `SHA256SUMS.txt`，自动创建/更新 GitHub Release 并生成变更日志（`.github/release.yml`）。

### 5.2 补丁与紧急修复（Hotfix）规则

- **严禁移动或覆写已发布的正式版 Tag**（如已存在 `v1.1.0`，禁止删改重打）。
- 所有修复必须递增 `PATCH` 位（如 `v1.1.1`），按标准流程重新提交流水线发布。
- 如因 CI/网络抖动导致同一 Tag 尚未完成全部资产上传，可直接在 GitHub Actions 重跑对应 Workflow（`publish-release` 使用 `--clobber` 幂等覆盖）。

### 5.3 演练（Dry Run）

通过 GitHub Actions 手动触发 `Release` 工作流并勾选 `dry_run: true`，可执行完整的版本校验、CI 门禁与全平台构建验证，但跳过发布 GitHub Release。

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

## 7. 签名 Secrets 与后续 OSS 自动同步预留

- **Tauri Ed25519 更新签名**：在仓库 Settings → Secrets and variables → Actions 中配置 `TAURI_SIGNING_PRIVATE_KEY`（与 `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` 如有密码），流水线即自动启用正式签名并产出 `.sig` / `.app.tar.gz` 更新产物；未配置时自动降级为无签名构建以保证安装包可正常产出。
- **阿里云 OSS 同步**：`.github/workflows/release.yml` 已预留 `upload_to_oss` 开关与占位步骤，后续补充 `OSS_ACCESS_KEY_ID` / `OSS_ACCESS_KEY_SECRET` 后即可将上述标准资产同步推送至 `assets/releases/`。
