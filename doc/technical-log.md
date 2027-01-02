# Technical log

This log lists each commit with its files and a short description, newest first. It covers the full history, which starts at `4243ae2`.

## Staged with this snapshot

Commit ID: assigned after this file is written. Reconcile it from Git on the next refresh.

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `cmd/sysvira-desktop/service.go` | Saves events and alerts before signing out of the hub, which can take 2 seconds. |
| Added | `cmd/sysvira-desktop/service_test.go` | Checks that order. |
| Modified | `internal/monitor/host.go`, `process_windows.go`, `process_linux.go`, `monitor_test.go` | Names the Windows drives whose activity this account can't read. gopsutil 4.26.12 leaves them out without an error. |
| Modified | `frontend/package.json`, `frontend/bun.lock` | Fixed versions of `minimatch`, `glob` and `js-beautify`, which only the development tools use. |
| Modified | `internal/engine/report.go`, `engine_test.go` | Leaves the drive names out of the report that people can share. |
| Modified | `CHANGELOG.md`, `README.md`, `doc/technical-log.md`, `docs/sysvira-plan.md` | Prepares 2.0.1. |

## f0a7f7a: chore(deps): update Go, interface and toolchain dependencies (#11)

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `go.mod`, `go.sum`, `frontend/package.json`, `frontend/bun.lock`, `THIRD_PARTY_NOTICES.md` | Updates the Go modules and interface packages. TypeScript stays on 5 and TanStack Table on 8. Bubble Tea 2.4.2 stops hidden terminal commands in displayed text. |
| Modified | `docker/Dockerfile`, `docker/browser.Dockerfile`, `go.mod` | Go 1.27.5, Bun 1.5.0 and Wails CLI 3.2.0. The `toolchain` line makes the Windows tests use the same Go version as the releases. |
| Modified | `.github/dependabot.yml` | Skips new major versions of TypeScript and TanStack Table, which need code changes or other tools first. |
| Modified | `doc/tech-stack.md`, `doc/technical-log.md`, `docs/sysvira-plan.md` | Current versions. |

## bf1c5cf: docs: record the 2.0.0 release

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `doc/releases.md`, `doc/technical-log.md`, `docs/sysvira-plan.md` | Records the 2.0.0 release. |

## 180e636: docs: update the README for 2.0.0

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `README.md`, `doc/technical-log.md` | Rights for a hub or agent, the request to connect, and the current version. |

## 227a2a8: fix(build): list licence files in the same order everywhere

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `build/notices.mjs`, `THIRD_PARTY_NOTICES.md` | Sorts licence files by name, so the list is the same on every computer. The check failed on GitHub without it. |

## 9750018: chore: ignore hub and agent data, logs and local settings

| Status | Paths | Change |
| --- | --- | --- |
| Modified | `.gitignore` | Ignores keys, databases and settings of a hub or agent that runs from the project folder. |

## 2a64cf9: docs: add instructions with screenshots

| Status | Paths | Change |
| --- | --- | --- |
| Added | `INSTRUCTIONS.md` | Step-by-step guide with pictures, from installing to uninstalling. |
| Modified | `README.md`, `CONTRIBUTING.md`, `docs/screenshots/`, `build/screenshots.sh` | Links to the guide, a shorter hub section, and captures of the hub, alerts and installer. |

## e9bfad8: feat: add a hub and agents, in the desktop app and the browser

| Status | Paths | Change |
| --- | --- | --- |
| Added | `internal/protocol/`, `internal/hub/`, `internal/agent/` | Hub and agents: keys, approval, certificates, history in SQLite, sign-in, web interface, and an agent that shares only what its administrator allows. |
| Added | `internal/setup/`, `cmd/sysvira/setup.go`, `cmd/sysvira/hub.go`, `cmd/sysvira/agent.go` | Setup, update and removal of the services, and commands for both roles. |
| Added | `internal/hublink/`, `internal/setup/found.go`, `cmd/sysvira-desktop/{hub,samplehub,hub_test}.go`, `frontend/src/views/Hub*.vue`, `frontend/src/components/{SideSwitch,Fingerprint}.vue`, `frontend/src/lib/{hub,version}.ts`, `frontend/e2e/app.mjs` | The hub inside the desktop app, with notifications, a tray entry and its checks. |
| Added | `internal/alerts/`, `internal/apps/`, `internal/sockets/traffic*.go`, `internal/monitor/containers*.go` | Alert states, use and traffic by app, and container readings. |
| Added | `frontend/hub.html`, `frontend/src/hub/`, `frontend/src/lib/ui.ts`, `frontend/src/views/AlertsView.vue`, `frontend/src/components/{AlertList,AlertTest,HubCard,StackChart}.vue` | Hub screens, stacked graphs, the Alerts screen and the hub connection card. |
| Added | `build/linux/{server.yaml,postinstall.sh,preremove.sh}`, `build/services-test.sh`, `frontend/e2e/{common,hub}.mjs` | Server packages, and checks of the services and hub screens. |
| Modified | `build/windows/installer.nsi`, `build/linux/nfpm.yaml`, `build/*.sh`, `Taskfile.yml`, `frontend/e2e/{run.sh,screens.mjs,tour.mjs}` | Installer pages for the role, services in packages, and browser checks that run side by side. |
| Modified | `internal/engine/`, `internal/events/`, `internal/config/`, `internal/domain/`, `internal/sockets/sockets.go`, `cmd/sysvira/main.go`, `cmd/sysvira-desktop/service.go`, `frontend/src/` | Alerts and readings by app in the desktop app. Fixes a data race on the number of processes. |
| Modified | `go.mod`, `go.sum`, `THIRD_PARTY_NOTICES.md` | SQLite and hidden password input. |
| Modified | `AGENTS.md`, `SYSTEM_TOOLS_PROJECT_SPEC.md`, `SECURITY.md`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md`, `doc/`, `docs/` | Rules, documentation and captures for the hub and agents. |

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
