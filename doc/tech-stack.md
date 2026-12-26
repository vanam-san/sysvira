# Technology stack

Taken from `go.mod`, `frontend/package.json`, `docker/` and the workflows. `go.sum` and `frontend/bun.lock` record every transitive version, and [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) lists what the released apps include.

## Go

| Module | Version |
| --- | --- |
| Go | 1.26.0 in `go.mod`, 1.26.12 in the toolchain image |
| `charm.land/bubbletea/v2` | v2.0.0 |
| `github.com/charmbracelet/x/ansi` | v0.11.6 |
| `github.com/godbus/dbus/v5` | v5.2.4 |
| `github.com/shirou/gopsutil/v4` | v4.26.9 |
| `github.com/wailsapp/wails/v3` | v3.1.0 |
| `github.com/yusufpapurcu/wmi` | v1.2.4 |
| `go.yaml.in/yaml/v3` | v3.0.5 |
| `golang.org/x/sys` | v0.48.0 |

## Interface

| Package | Version |
| --- | --- |
| `@lucide/vue` | 1.96.0 |
| `@tanstack/vue-table` | 8.21.3 |
| `@vueuse/core` | 15.1.0 |
| `@wailsio/runtime` | 3.1.0 |
| `class-variance-authority` | 0.7.1 |
| `cn` | 0.5.2 |
| `reka-ui` | 2.12.0 |
| `tw-animate-css` | 1.4.0 |
| `uplot` | 1.6.32 |
| `vue` | 3.5.46 |
| `vue-sonner` | 2.1.0 |
| shadcn-vue component source | 2.9.0 |

## Development tools

| Tool | Version |
| --- | --- |
| `@tailwindcss/vite` | 4.3.5 |
| `@types/node` | 26.6.6 |
| `@vitejs/plugin-vue` | 6.0.11 |
| `@vue/test-utils` | 2.6.0 |
| `axe-core` | 4.14.1 |
| `eslint` | 10.15.0 |
| `eslint-plugin-vue` | 10.12.1 |
| `happy-dom` | 21.0.4 |
| `playwright-core` | 1.57.0 |
| `prettier` | 3.10.1 |
| `tailwindcss` | 4.3.5 |
| `typescript` | 5.9.3 |
| `typescript-eslint` | 8.73.0 |
| `vite` | 8.3.8 |
| `vitest` | 5.1.1 |
| `vue-eslint-parser` | 10.4.0 |
| `vue-tsc` | 3.3.14 |
| Bun | 1.4.5 |
| Node.js | 26, image tag `node:26-trixie-slim` |
| Wails CLI | v3.1.0 |
| govulncheck | v1.10.0 |
| Toolchain image | `ubuntu:24.04`, with its GTK 4, WebKitGTK 6.0 and NSIS packages (not pinned) |
| Browser image | `debian:trixie-slim`, with its Chromium package (not pinned) |

## Choices

- **Go's own WebAssembly runtime** runs the live demo, so its sample data and views can't drift from the app. `build/web.sh` copies `wasm_exec.js` from the Go version in the toolchain image.
- **uPlot** draws the charts. A minimal line chart took 53 KB minified, against 508 KB with Apache ECharts 6.1.0.
- **Row windowing and the treemap** are about 100 lines of project code, which saves two dependencies.
- **Ubuntu 24.04** is the build system for Linux, because programs built there also run on newer systems.
