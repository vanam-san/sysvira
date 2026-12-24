# Technical log

This log lists each commit with its files and a short description, newest first. It covers the full history, which starts at `4243ae2`.

## Staged with this snapshot

Commit ID: assigned after this file is written. Reconcile it from Git on the next refresh.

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
