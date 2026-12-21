# 熊掌柜 Ozon 工具箱

[原生工作区与快捷键](../docs/gpui-desktop.md) · [版本管理](../docs/versioning-and-release.md) · [构建矩阵](../.github/workflows/gpui.yml)

| 路径 | 职责 |
| --- | --- |
| [toolbox-desktop](crates/toolbox-desktop/src/main.rs) | GPUI 窗口、平台菜单、输入、商品选择、画布、任务和账户界面 |
| [toolbox-core](crates/toolbox-core/src/lib.rs) | HTTP、SSE、SQLite、凭据、图片缓存、任务模型、导出和更新验签 |
| [packaging](packaging) | NSIS、WiX 与 macOS 应用模板 |
| [src-tauri](src-tauri) 和 [src](src) | 旧版安装与更新兼容渠道，独立于原生 Cargo 工作区 |

## 开发与验证

Rust 工具链由 [rust-toolchain.toml](rust-toolchain.toml) 固定，依赖由 [Cargo.lock](Cargo.lock) 锁定。版本来自仓库根目录的 [VERSION](../VERSION)。构建和测试在 Dev Server 容器或 GitHub Actions 执行，Windows 本机用于验收。原生客户端无需 Node 运行时、WebView 或前端构建产物。

在仓库根目录运行版本、打包和静态检查。打包脚本使用 Node 22。

```sh
node scripts/version.mjs check
node --test scripts/gpui-packaging.test.mjs scripts/release-scripts.test.mjs scripts/auto-version.test.mjs
ast-metrics lint --config .ast-metrics.yml
```

在 `toolbox/` 运行原生检查。GPUI 的窗口交互测试使用测试平台。

```sh
cargo fmt --all -- --check
cargo clippy --workspace --all-targets --locked -- -D warnings
cargo test --workspace --locked
cargo build --release --locked -p toolbox-desktop
```

Linux 图形调试需要可用的显示服务、Vulkan 驱动与中俄文字体。以下示例仅适用于容器内运行且有本地 API 服务的调试构建。

```sh
TOOLBOX_DEV_ORIGIN=http://127.0.0.1:8080 \
TOOLBOX_DEV_DATA=/tmp/ozon-toolbox-preview \
cargo run --locked -p toolbox-desktop
```

`TOOLBOX_DEV_ORIGIN` 只允许回环 HTTP 地址或正式域名。`TOOLBOX_DEV_DATA` 将数据库、图片和调试凭据隔离到指定路径。Release 构建忽略这两个变量，使用系统目录和 `https://ecommercialbox.xzg.info`。

## 跨语言契约

[原生契约测试](../server/backend/internal/http/clientapi/native_contract_test.go)启动 Gin 及生成队列，由 [Rust 测试](crates/toolbox-core/tests/server.rs)调用真实接口。测试使用独立 PostgreSQL 17 和 RustFS 实例，短信送达与外部 AI 使用测试实现。测试数据包括注册、兑换、会话恢复、冻结、确认文案、精修、版本生效、导出、复制、普通生成、取消及解冻。

在与 [CI](../.github/workflows/ci.yml) 相同的环境配置 `TEST_DATABASE_URL`、`TEST_S3_ENDPOINT` 和 `e-commercial-box` 测试桶。Go 进程、Cargo 和 RustFS 临时下载链接需要互通。仅可使用可清空的隔离测试库。

```sh
# toolbox/
cargo test --locked -p toolbox-core --test server --no-run
cd ../server/backend
TOOLBOX_TEST_NATIVE=1 go test -p 1 -race -count=1 ./internal/http/clientapi -run '^TestNativeDesktopContract$' -v
```

## 安装包

[构建脚本](../scripts/package-gpui.mjs)读取根版本号。Windows 使用 NSIS 和 WiX 3，macOS 使用系统工具生成应用归档、DMG 和 PKG。每个平台附带独立 SHA-256 清单。[包验证](../scripts/verify-gpui-bundle.mjs)仅在临时 GitHub 托管运行器执行安装测试。Windows 验证 NSIS 安装、重复安装、卸载及 MSI 安装、修复、卸载。macOS 验证 PKG 安装、重复安装、只读挂载 DMG，并核对应用签名、架构与各包中的程序文件。正式标签使用同一构建矩阵，按[发布清单](../scripts/stage-gpui-release.mjs)汇总桌面端、管理后台和服务端文件，附带 `SHA256SUMS.txt` 与 GitHub 构建来源证明。自动推送条件见[版本与发布](../docs/versioning-and-release.md)。
