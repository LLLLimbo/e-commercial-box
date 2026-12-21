## Notice

- TDD driven
- Simplicity is always the top priority.
- Maintain good module coupling and re-usability.
- Container-driven development.
- Use [ast-metrics](https://github.com/ast-metrics/ast-metrics) to enforce code quality standards.
- For utility functions and tools, if a mature third-party library is available and the benefits of adopting it clearly outweigh the additional bundle size, it should be used whenever possible.
- After completing frontend page development, perform a visual inspection in the browser to ensure the implementation is correct and the layout is polished, visually appealing, and well-organized.
- Avoid direct compilation, builds, and heavy dev containers on the local Windows machine; use the local machine for acceptance testing and visual verification, and execute builds, tests, and container development on the remote Dev Server or GitHub Actions.

## Dev Server

- Host: `192.168.3.213`
- User: `limbo`
- Workspace: `/home/limbo/panjue/e-commercial-box`
- Auth: Prefer SSH key authentication; local fallback credentials are kept in git-ignored `.dev-server.local` (never commit plaintext passwords to `AGENTS.md` or Git).
- Live E2E Env: Real external service credentials (AI upstream, Aliyun SMS, self-hosted RustFS S3) are stored locally in git-ignored `.env.local` (never commit secrets to Git).

## CI

- Github actions for compiling, testing, and releasing.
- Versioning & Release specification: `docs/versioning-and-release.md` (root `VERSION` is the single source of truth, validated/synced via `node scripts/version.mjs`, automated via `.github/workflows/release.yml` on `v*.*.*` tags).

## Publish Platform

Windows & MacOS

## Client Architect

- Language: Rust
- Native desktop: GPUI 0.3.0 + GPUI Kit 1.1.0 (`toolbox/crates/toolbox-desktop`)
- Shared Rust core: `toolbox/crates/toolbox-core`. The legacy Tauri client remains isolated for existing releases.
- Database: sqlite
- Production API Domain: `https://ecommercialbox.xzg.info`

## Server Architect

- Language: Go 1.27.3
- Web Framework: Gin v1.12.0
- Frontend Framework: React Ant Design Pro 6.0.3
- Database: postgres 17
- Object Storage: Self-hosted RustFS (`https://oss.xzg.info`, S3-compatible, Path-Style), Aliyun OSS also supported.

## UI Style

- Native workspace, controls, data paths and distribution targets are documented in `docs/gpui-desktop.md`. Use the native window for GPUI visual acceptance and the browser for web pages.

- Client Desktop (`熊掌柜Ozon工具箱`): Google Gemini-inspired modern AI desktop studio — tonal surface elevation (`#F0F4F9` / `#FFFFFF` light default, `#131314` / `#1E1F20` dark mode), soft rounded containers (`16px`/`12px`) and pill CTAs (`9999px`), subtle Gemini blue-violet-coral AI sparkle accents & iridescent shimmer skeletons during image generation, smooth `cubic-bezier(0.2, 0, 0, 1)` transitions (`prefers-reduced-motion` supported). Full spec in `docs/ui-ux-design.md`.
- Admin Console: Standard React Ant Design Pro 6.0.3 (`ProLayout` + `ProTable`).
