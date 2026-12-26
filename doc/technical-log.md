# Technical log

This log lists each commit with its files and a short description, newest first. It covers the full history, which starts at `4243ae2`.

## Staged with this snapshot

Commit ID: assigned after this file is written. Reconcile it from Git on the next refresh.

| Status | Paths | Change |
| --- | --- | --- |
| Added | `cmd/sysvira-web/main_js.go`, `internal/disk/identify_js.go`, `internal/events/source_js.go`, `internal/inventory/inventory_js.go`, `internal/monitor/platform_js.go` | Compiles the engine to WebAssembly with sample data only. |
| Added | `frontend/src/web/` | The live demo's page: engine bridge, made-up files for disk scans, and the README tour on narrow screens. |
| Modified | `frontend/vite.config.ts`, `frontend/src/App.vue`, `frontend/src/lib/store.ts` | A `web` build mode. The demo shows a download link in place of the compact window button. |
| Added | `build/web.sh`, `frontend/e2e/run-web.sh`, `frontend/e2e/serve.mjs`, `frontend/e2e/web.mjs`, `.github/workflows/demo.yml` | Builds and checks the demo, and publishes it to GitHub Pages from `master`. |
| Modified | `Taskfile.yml`, `build/check.sh`, `.gitignore`, `frontend/.prettierignore`, `frontend/eslint.config.js` | `task web`, a vet of the demo's Go code, and ignored build output. |
| Modified | `AGENTS.md`, `CHANGELOG.md`, `CONTRIBUTING.md`, `README.md`, `doc/`, `docs/sysvira-plan.md` | Describes the demo. |

## 36d3cc2: docs: record the 1.0.0 release

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `doc/releases.md`, `doc/technical-log.md`, `docs/sysvira-plan.md` | Records the 1.0.0 release. |

## 46eeb3b: fix(desktop): draw the window when LANG is C.UTF-8

| Status | Paths | Change |
| --- | --- | --- |
| Added | `frontend/src/lib/language.ts`, `frontend/src/lib/language.test.ts` | Replaces an invalid browser language, which left the Linux window blank under `LANG=C.UTF-8`. |
| Modified | `frontend/src/main.ts` | Loads that fix first. |
| Modified | `CONTRIBUTING.md`, `docs/sysvira-plan.md`, `doc/technical-log.md` | Release check as a normal user, and this log. |

## 429a4d1: ci: fix release notes step and quiet Dependabot

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `.github/workflows/release.yml` | Writes the release notes to a folder the runner can use. |
| Modified | `.github/dependabot.yml` | Groups Docker updates and keeps the Ubuntu 24.04 base. |
| Modified | `CHANGELOG.md`, `doc/technical-log.md` | Release date and this log. |

## 23952f4: docs: add a live README tour and trim CI

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `.github/workflows/ci.yml` | Two jobs instead of three. The browser checks now run locally. |
| Added | `build/screenshots.sh`, `frontend/e2e/tour.mjs`, `docs/screenshots/tour.webp` | An animated README tour recorded from the running app. |
| Modified | `frontend/e2e/run.sh`, `Taskfile.yml` | `task screenshots` checks every screen and refreshes the README images. |
| Modified | `internal/engine/engine.go`, `internal/engine/engine_test.go` | Sample charts no longer have a hole where the made-up history meets live samples. |
| Modified | `docs/screenshots/*.png`, `README.md`, `AGENTS.md`, `CONTRIBUTING.md`, `doc/`, `docs/sysvira-plan.md` | New captures and matching documentation. |

## 4243ae2: feat: add Sysvira desktop and terminal system monitor

326 files, all added.

| Paths | Change |
| --- | --- |
| `cmd/`, `internal/`, `go.mod`, `go.sum` | Both programs, the engine, collectors, event sources, disk tools and reports. |
| `frontend/` | Vue interface with its unit and browser checks. |
| `build/`, `docker/`, `Taskfile.yml`, `.github/` | Packages for Windows, Ubuntu and Fedora, toolchain images, CI and draft releases. |
| `doc/`, `docs/` and the Markdown files in the root | Documentation, screenshots and the MIT license. |
