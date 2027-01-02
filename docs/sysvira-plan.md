# Sysvira build plan

Sysvira ("your system's hero") is a local, read-only system monitor for Windows and Linux (Ubuntu and Fedora).
It replaces the working name `syskit`, which conflicts with a registered trademark.

- Owner: [vanam-san](https://github.com/vanam-san)
- Module path: `github.com/vanam-san/sysvira`
- License: MIT, copyright 2026 vanam-san
- Programs: `sysvira` (terminal) and `sysvira-desktop` (desktop)
- Config folder: `vanam/sysvira`

## Progress

Last updated 2 January 2027. Versions 1.0.0 and 2.0.0 are released on GitHub. Version 2.0.0 adds the hub and agents.

### Hub and agents: checked

| Check | Result |
| --- | --- |
| Go tests with the race detector, vet for both systems, `govulncheck`, interface lint, types and unit tests | Pass on Linux |
| Go tests run natively on Windows 11 | Pass. Traffic by app, setup and monitor tests also pass as an administrator |
| Hub and agent services on Windows 11, set up with `sysvira setup` | Install, accept, readings, share, crash restart, update, remove access and removal work. An ordinary account can't read the data, change the program or stop the agent |
| Hub as Local Service with its own identity | No profile folder is left, and other services on that account can't change the rights of the hub's files. Checked with the installed service |
| Windows Firewall rule | Private networks only, for one port and program, and gone after removal |
| Hub and agent together in a WSL 2 virtual machine, Fedora 45 | Install, accept, readings and crash restart work |
| Hub screens in light and dark, at 1240 pixels and as a phone at 390 pixels | No accessibility, overflow or console problems |
| `task services`: packages on Ubuntu 24.04 and Fedora 45 with systemd | Setup, matching codes, approval, readings, sharing, restart, update, removal and uninstall work |
| 50 agents that report ten times as often as usual | Slowest page 14 ms |
| Container readings against Docker's own `stats` | Agree |
| Hub inside the desktop app, light and dark: connect, compare, sign-in, changed identity, no answer, other versions, all screens | No accessibility, overflow or console problems |
| Hub inside the desktop app on Windows 11, with sample data | `--hub` opens it, and connecting and accepting a machine work |
| Hub from the Windows installer, with agents from the server packages on Fedora 45 and Ubuntu 26.04 in WSL | Both accepted and sending readings |
| Windows installer pages, in Wine | Drawn correctly |

### Hub and agents: not checked

- The Windows installer's agent and update steps. Its hub step worked on the second try. The first try stopped before setup ran, for an unknown reason.
- Notifications and the tray entry from a real hub.
- Two WSL systems share control groups, so services with the same name, such as both agents, land in one group. One restart took two minutes because of it.
- A machine that was just accepted shows as offline until its first readings arrive.
- Changing shares from the desktop app, which asks for an administrator.
- ARM64 server packages were only built.
- Months of real history, and a hub on a slow computer.

### Version 2.0.1: not checked

- The desktop app with Wails 3.2.0, opened by hand on Windows and Linux. Wails changed how windows close, the tray, notifications and how a second start is noticed.
- The terminal app with Bubble Tea 2.4.2, in a real terminal.
- A Windows drive that really denies access to its disk activity. The tests use made-up drives.

## Progress of 1.0.0


### Checked

| Check | Result |
| --- | --- |
| Go format, vet, tests with the race detector, `govulncheck` | Pass on Linux |
| Go tests run natively on Windows 11 | Pass |
| Interface lint, types and 16 unit tests | Pass |
| 31 screen states in light and dark, including 900x600 and 200% text | No accessibility, overflow or console problems, and no request leaves the app |
| Scrolling 5,000 processes | Median frame 16.7 ms, 95% under 20 ms, worst about 110 ms |
| Windows installer | Silent install and uninstall leave nothing behind |
| `.deb` on Ubuntu 24.04 and `.rpm` on Fedora 45, in containers with a virtual display | Install, draw the window as a normal user with the browser sandbox on, and uninstall |
| Live event sources | Windows: log, memory, devices, power, sessions and services report as available. Fedora in WSL: journal, process and port events seen |
| Cost with live data on Windows | About 2% of one core for Sysvira, 14% and 520 MiB with WebView2 |

### Not checked

- Real Ubuntu and Fedora desktops: tray, notifications, sleep and wake, sign-in, USB and drive events, Wayland.
- On Windows: a real sleep, USB, lock or notification event reaching the timeline, and the file dialogs for choosing folders and exporting.
- GPU, sensors, disk health and Wi-Fi on Linux hardware.
- The browser checks don't run in CI. Run `task screens` before a release.
- ARM64 programs were only built.
- Trademark databases for the name Sysvira.

### Known limits

- The Windows files aren't signed, so SmartScreen may warn.
- The tray shows CPU and memory as a tooltip, not as drawn meters.

### Repository settings to use

- Description: Local, read-only system monitor for Windows and Linux: processes, disk space, network and a timeline of events.
- Topics: `system-monitor`, `process-viewer`, `disk-usage`, `network-monitor`, `windows`, `linux`, `ubuntu`, `fedora`, `wails`, `go`, `vue`, `shadcn-vue`, `tui`
- Turn on private vulnerability reporting, which `SECURITY.md` relies on.

## Decisions

| Topic | Decision |
| --- | --- |
| Desktop framework | Wails v3, from [wails-template-vue-tailwind](https://github.com/vanam-san/wails-template-vue-tailwind) v1.3.0. Go lets the existing collectors carry over. |
| UI | Vue 3, TypeScript, Tailwind CSS 4, shadcn-vue on every screen, Lucide icons, TanStack Table, one chart library chosen in step 1 |
| Terminal app | Kept. It shares the collectors with the desktop app. |
| Platforms | Desktop only: Windows 10/11, Ubuntu 24.04 or newer, and current Fedora. macOS is postponed: remove it from CI, releases and docs, and write no macOS code. |
| Safety | Read-only. No ending processes, deleting files, service control, packet capture, cloud features or telemetry. |
| Missing data | Shown as `partial`, `unsupported`, `permission_required` or `temporarily_unavailable`, never as zero |

## Architecture

```text
cmd/sysvira            terminal app and CLI
cmd/sysvira-desktop    Wails app and its services
frontend/              Vue app
internal/domain        shared types, capability states, event format
internal/monitor       CPU, memory, GPU, sensors, processes
internal/disk          volumes, scanner, duplicates, scan history
internal/sockets       TCP/UDP sockets and owners
internal/events        event store, rules, OS sources
internal/inventory     startup apps, services, scheduled tasks, report
internal/config        settings
internal/tui           terminal screens
```

Collectors never import Wails or Bubble Tea. OS code sits behind small interfaces and build tags.
Collection is asynchronous and cancellable, with bounded workers, histories and event storage.

## Steps

### 1. Foundation
- Rename to Sysvira, add the MIT license, and update `AGENTS.md`, the specification and `PLAN.md`,
  which currently rule out a GUI.
- Add the Wails app, theme, sidebar, command palette, shared components and `doc/` folder.
- Compare chart libraries with live data and pin the choice.

Done when both programs build and the desktop shell opens in light and dark themes.

### 2. Collectors
- Add shared types and capability states. Stop dropping collector errors silently.
- Add the common event format and bounded event store.

Done when each collector reports data plus its status, with tests using fake collectors.

### 3. Overview and Processes
- Overview: CPU, per-core, memory, swap, disk, network, GPU, battery and sensor cards with history.
- Processes: tree and flat views, search, sorting, column choice, pinning, pause, threads, open
  files, connections, timeline and "what is using this file?".
- Command lines stay hidden until revealed.

### 4. Events shared by both systems
- Processes started, exited or using high CPU or memory for a set time.
- Network interface, IP address and listening port changes.
- Drives added or removed, disk nearly full, watched folder growth.
- Sleep, wake, battery low, charger connected.
- Scan finished, data source failed or recovered.
- Timeline with search, filters, pause, rules, notifications and export.

### 5. OS-specific events

| | Windows | Linux |
| --- | --- | --- |
| Services | Service status notifications | systemd units and jobs |
| System log | Event Log: System, Application | systemd journal |
| Memory | Low-memory notification | PSI, out-of-memory kills |
| Hardware | Device changes | udev |
| Sessions | Lock, unlock, sign-in | logind |
| Limits | Security log needs a privilege | Journal may need `systemd-journal` |

Snapshots can miss very short-lived processes.

### 6. Disk
- Volumes, cancellable scan, treemap, largest files and folders, file types, search and export.
- Duplicates (opt-in hashing), empty folders, old large files, broken links, scan comparison.
- Symlinks, junctions and other mounted filesystems are skipped by default.

### 7. Network, startup and services
- Sockets with filters, owners, states, new-port marks and connection history.
- Optional hostname lookup, off by default. Wi-Fi details where available.
- Read-only lists of startup apps, services and scheduled tasks.

### 8. Hardware extras, reports, polish and release
- GPU, sensors, SMART and containers where a supported source exists.
- System report as JSON or HTML with sensitive values removed.
- CLI: `sysvira events --json`, `sysvira disk scan --json`, `sysvira report`.
- Settings, custom dashboard, compact window, tray meters.
- Windows installer, `.deb` for Ubuntu, `.rpm` for Fedora, checksums and CI for Windows and Linux.

## UI targets

- Light, dark and system themes, accent colour, compact and comfortable spacing.
- Designed loading, empty, error, unsupported and permission views.
- Tables scroll smoothly with 5,000 rows, and selection survives refreshes.
- Works from 900x600 up, and at 200% text size.
- Full keyboard use, visible focus, reduced motion, no meaning by colour alone.
- Automated accessibility checks find no serious issues.

## README and project files

- README: logo, badges, screenshots, features, platform support table, install, build, shortcuts,
  configuration, privacy, limitations, roadmap, contributing and license.
- Real screenshots of every screen in light and dark, taken from the running app. Personal details
  such as host name, user name, IP addresses and paths are replaced with sample data first.
- App icon as SVG and platform icons.
- `LICENSE` (MIT), `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md`, `CODE_OF_CONDUCT.md`,
  issue and pull request templates.
- GitHub setup for vanam-san: `.github/CODEOWNERS`, `SUPPORT.md`, `.gitattributes`, `.editorconfig`, dependency
  updates, CI and release workflows, third-party license notices (including the MIT notice of the Wails
  starter), and a suggested repository description and topics. No personal email address in any file.
- `doc/`: architecture diagram, technical log, technology stack and release log.

## Checks

- Go: `gofmt`, `go vet`, `go test`, `go test -race`, builds for each target.
- Frontend: lint, type check, unit tests, build, accessibility.
- Builds and tests run in the `fedora-docker` WSL distro. The Windows app is cross-built there and
  launched on Windows to check it.
- Test the `.deb` on Ubuntu and the `.rpm` on Fedora, in containers or the Fedora WSL distro.

## Risks

- Wails v3 is new. Versions are pinned and collectors stay independent of it.
- Linux needs GTK 4 and WebKitGTK 6.0, which excludes older distributions.
- Desktop builds need native toolchains. ARM64 installers go beyond the starter.
- The name resembles Avira. Trademark databases have not been checked.

## Needs the owner

Commits, pushing, creating the GitHub repository and publishing releases wait for explicit approval.
