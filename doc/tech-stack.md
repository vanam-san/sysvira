# Technology stack

Taken from `go.mod`, `frontend/package.json`, `docker/` and the workflows. `go.sum` and `frontend/bun.lock` record every transitive version, and [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md) lists what the released apps include.

## Go

| Module | Version |
| --- | --- |
| Go | 1.26.0 as the minimum in `go.mod`, 1.27.5 as its toolchain and in the toolchain image |
| `charm.land/bubbletea/v2` | v2.4.2 |
| `github.com/charmbracelet/x/ansi` | v0.12.0 |
| `github.com/godbus/dbus/v5` | v5.2.4 |
| `github.com/shirou/gopsutil/v4` | v4.26.12 |
| `github.com/wailsapp/wails/v3` | v3.2.0 |
| `github.com/yusufpapurcu/wmi` | v1.2.4 |
| `go.yaml.in/yaml/v3` | v3.0.6 |
| `golang.org/x/sys` | v0.51.0 |
| `golang.org/x/term` | v0.49.0 |
| `modernc.org/sqlite` | v1.64.0 |

## Interface

| Package | Version |
| --- | --- |
| `@lucide/vue` | 1.96.0 |
| `@tanstack/vue-table` | 8.21.3 |
| `@vueuse/core` | 15.1.0 |
| `@wailsio/runtime` | 3.2.0 |
| `class-variance-authority` | 0.7.1 |
| `cn` | 0.5.2 |
| `reka-ui` | 2.13.1 |
| `tw-animate-css` | 1.5.0 |
| `uplot` | 1.6.32 |
| `vue` | 3.5.48 |
| `vue-sonner` | 2.1.0 |
| shadcn-vue component source | 2.9.0 |

## Development tools

| Tool | Version |
| --- | --- |
| `@tailwindcss/vite` | 4.3.5 |
| `@types/node` | 26.6.12 |
| `@vitejs/plugin-vue` | 6.1.2 |
| `@vue/test-utils` | 2.6.0 |
| `axe-core` | 4.14.1 |
| `eslint` | 10.17.0 |
| `eslint-plugin-vue` | 10.14.0 |
| `happy-dom` | 21.0.4 |
| `playwright-core` | 1.66.1 |
| `prettier` | 3.10.3 |
| `tailwindcss` | 4.3.5 |
| `typescript` | 5.9.3 |
| `typescript-eslint` | 8.79.0 |
| `vite` | 8.4.6 |
| `vitest` | 5.1.2 |
| `vue-eslint-parser` | 10.5.1 |
| `vue-tsc` | 3.4.5 |
| Bun | 1.5.0 |
| Node.js | 26, image tag `node:26-trixie-slim` |
| Wails CLI | v3.2.0 |
| govulncheck | v1.10.0 |
| Toolchain image | `ubuntu:24.04`, with its GTK 4, WebKitGTK 6.0 and NSIS packages (not pinned) |
| Browser image | `debian:trixie-slim`, with its Chromium package (not pinned) |

## Choices

- **uPlot** draws the charts. A minimal line chart took 53 KB minified, against 508 KB with Apache ECharts 6.1.0.
- **Row windowing and the treemap** are about 100 lines of project code, which saves two dependencies.
- **modernc.org/sqlite** stores the hub's history. It needs no C compiler, so the hub stays one file for every system.
- **Ubuntu 24.04** is the build system for Linux, because programs built there also run on newer systems.
