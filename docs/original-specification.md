> This is the original brief for `syskit`, kept for reference. [SYSTEM_TOOLS_PROJECT_SPEC.md](../SYSTEM_TOOLS_PROJECT_SPEC.md) replaces it.

# Vanam System Tools — Project Specification

**Product name:** Vanam System Tools  
**Suggested command/binary:** `syskit`  
**Product type:** Cross-platform terminal system-monitoring and inspection application  
**Target OS:** Windows 10/11, Linux, macOS  
**Primary language:** Go  
**TUI framework:** Bubble Tea v2  
**Specification status:** Build-ready product brief; implementation details may be refined after repository inspection.

---

## 0. Instructions for Claude Code / Codex

You are the senior Go engineer implementing **Vanam System Tools (`syskit`)**. Read this entire specification before changing files.

1. Inspect the repository and existing code before making changes. Preserve working conventions unless they conflict with this specification.
2. If the repository is empty, initialize a clean Go module and project structure. Use a clear module path placeholder only when the repository's actual Git remote is not available; document it so it can be changed easily.
3. Before implementation, create `PLAN.md` containing the proposed package structure, milestones, risks, and platform-specific decisions. Then implement the first milestone rather than stopping after the plan.
4. Work in small, compiling increments. Run formatting, tests, linting when configured, and builds after each meaningful milestone.
5. Do not fake metrics, process data, disk information, or socket information. When a capability is unavailable, show `unsupported`, `permission required`, or a useful error state.
6. Do not silently substitute one platform's implementation for another. Keep OS-specific collection behind interfaces and build-tagged files or dedicated platform packages.
7. Do not add destructive functionality. The disk browser is read-only in the initial release. Do not delete, move, truncate, or modify files.
8. Avoid unnecessary dependencies. Check the current official documentation and compatibility of dependencies before selecting versions. Pin versions in `go.mod` and commit `go.sum`.
9. Do not implement every advanced feature before the MVP works. Follow the phases and acceptance criteria below.
10. At the end of each milestone, summarize changed files, tests run, known limitations, and the next milestone.

**Definition of success:** a useful, polished TUI with honest capability reporting that builds and runs natively on Windows, Linux, and macOS.

---

## 1. Product vision

Vanam System Tools is one cohesive terminal application that brings three everyday system-administration workflows together:

- **gopulse:** live system resource and process monitoring.
- **diskpilot:** interactive disk and directory usage exploration.
- **sockview:** active socket and network-connection inspection.

These are modules/screens inside one product, not three separate executables or repositories. The application should feel like a focused systems utility rather than a general-purpose dashboard.

### Target users

- Developers who want to understand what their machine is doing.
- Linux, Windows, and macOS power users.
- System administrators and DevOps engineers.
- Homelab operators and people troubleshooting local machines.

### Product principles

1. **Cross-platform first:** Windows, Linux, and macOS are first-class supported platforms.
2. **Read-only monitoring:** inspect local system state and report findings without changing processes, files, or system settings.
3. **Fast and lightweight:** low idle CPU use, bounded memory, and no unnecessary background services.
4. **Useful without administrator privileges:** use least privilege and degrade gracefully when elevated access is required.
5. **Honest data:** distinguish zero values from unavailable or unsupported values.
6. **Keyboard-first:** every important action must be accessible without a mouse.
7. **Consistent UX:** one theme, navigation model, status bar, help view, and configuration format.

---

## 2. Scope and non-goals

### In scope for v1

- One TUI application with a dashboard and three functional modules.
- CPU, memory, disk, network-interface, process, filesystem, and socket information where the OS exposes it.
- Interactive directory-size scanning and navigation.
- Active TCP/UDP connection and listening-socket listing.
- Search, sorting, filtering, refresh intervals, and graceful error handling.
- JSON output for selected non-interactive commands where practical.
- Windows, Linux, and macOS builds for amd64 and arm64 where supported by the Go toolchain and dependencies.

### Explicitly out of scope for v1

- Remote fleet monitoring or an agent/server architecture.
- A web dashboard, GUI, or browser interface.
- Kernel drivers, kernel modules, or mandatory eBPF functionality.
- SMART health inspection as a guaranteed cross-platform feature.
- Reliable per-process network bandwidth attribution on every OS.
- Automated cleanup, deletion, or file modification.
- Container orchestration or cloud monitoring.
- Process control, automated remediation, and hosted telemetry or data export services.
- Running as a privileged system daemon.

Advanced and platform-specific features may be added later, but must not compromise the common experience.

---

## 3. Platform support contract

### Required release targets

| OS | Architectures | Artifact |
|---|---|---|
| Windows 10/11 | amd64, arm64 | `syskit.exe` in `.zip` |
| Linux | amd64, arm64 | `syskit` in `.tar.gz` |
| macOS | amd64, arm64 | `syskit` in `.tar.gz` |

Native CI tests must run on all three operating systems. Cross-compilation alone is not sufficient proof of compatibility.

### Platform-specific implementation guidance

| Capability | Windows | Linux | macOS |
|---|---|---|---|
| CPU/memory/processes | Windows APIs via supported Go library | `/proc`, `/sys`, supported Go library | Mach/sysctl via supported Go library |
| Filesystems | Windows volume and filesystem APIs | mount and filesystem APIs | APFS and mounted-volume APIs |
| Socket table | IP Helper API or supported library | `/proc/net`, netlink, supported library | native socket inspection APIs or supported library |
| Temperature/sensors | Optional; hardware/driver dependent | Optional; sensor availability dependent | Optional; hardware/API dependent |

Use a cross-platform library for common metrics where its coverage is adequate. A reasonable starting point is `github.com/shirou/gopsutil/v4`; its documentation describes common metrics and notes that information differs by platform. Verify the exact API and support when implementing each feature. Avoid making the UI depend directly on third-party library structs.

### Permission behavior

- The application must not require administrator/root privileges to launch.
- A process or socket may have missing owner/PID information when the OS denies access. Show the record and indicate why details are unavailable when possible.
- Never recommend running the whole application as administrator as the default fix.
- If a feature requires elevated privileges, explain the specific feature and permission rather than failing the entire application.

### Capability reporting

Represent feature support explicitly. Each collector should return data plus status/diagnostics. Do not use an empty slice or `0` to mean “unsupported”. Provide at least these states:

- `available`
- `partial`
- `unsupported`
- `permission_required`
- `temporarily_unavailable`

---

## 4. User experience and navigation

### Main navigation

Use a full-screen Bubble Tea application with these top-level screens:

1. **Overview** — machine summary and live resource cards.
2. **Monitor** — CPU, memory, disk I/O, network throughput, and process table.
3. **Disk** — filesystem list, directory browser, scan progress, and size breakdown.
4. **Sockets** — active TCP/UDP sockets and listening ports.
5. **Help / Settings** — shortcuts, refresh interval, units, theme, and config location.

A compact header should show product name, hostname, OS/architecture, and current screen. A footer should show contextual keyboard shortcuts and status messages.

### Suggested keyboard shortcuts

| Key | Action |
|---|---|
| `1` | Overview |
| `2` | Monitor |
| `3` | Disk |
| `4` | Sockets |
| `?` | Help |
| `tab` / `shift+tab` | Move between panels or tabs |
| `/` | Search/filter current table |
| `s` | Change sort column/direction |
| `r` | Refresh current data / rescan when safe |
| `enter` | Inspect selected item |
| `esc` | Back / clear filter / close dialog |
| `q` | Quit (confirm if a scan or capture-like operation is active) |
| `ctrl+c` | Quit cleanly |

Shortcuts must be documented in the Help screen and README. Avoid shortcut collisions with text input.

### Terminal behavior

- Support 80x24 as a minimum usable size. Show a concise resize warning below that size.
- Adapt to light and dark terminal backgrounds where feasible; also allow explicit theme selection.
- Never rely on emoji or special glyphs for essential information.
- Use plain-text fallbacks for terminals with limited color support.
- Keep tables readable by truncating or horizontally scrolling long paths and command lines.
- Use a single shared formatting layer for bytes, rates, durations, percentages, and timestamps.

---

## 5. Feature requirements

### 5.1 Overview

Display:

- Hostname, OS, architecture, kernel/OS version when available.
- Uptime.
- CPU utilization and logical core count.
- Memory used/total and percentage.
- Root/system volume usage plus other mounted volumes summary.
- Network interface RX/TX rates.
- Process count when available.
- Capability/permission warnings in a small status area.

The overview must not block while collectors run. Show loading placeholders and then update each card as data arrives.

### 5.2 gopulse — system monitor

#### MVP requirements

- Live total CPU utilization.
- Per-core CPU utilization where supported.
- Memory and swap utilization where supported.
- Disk/filesystem usage by mount point.
- Disk read/write counters where supported.
- Network-interface receive/transmit rates.
- Process list with PID, name, CPU, memory, and user when available.
- Sort processes by CPU or memory.
- Filter processes by PID/name.
- Open a process detail view showing executable path, parent PID, start time, user, and command line where permitted.
- Configurable refresh interval; default 1 second for fast metrics and a slower interval for expensive process collection if necessary.

#### Later enhancements

- Process tree.
- Per-process network connections (not per-process bandwidth unless reliably supported).
- Alerts for configurable CPU/memory thresholds.
- Historical sparklines over a bounded time window.
- Process start/exit event tracking.
- Sensor/temperature display when the platform exposes trustworthy readings.

#### Metric correctness

- Calculate rates from counter deltas and elapsed time; protect against counter reset, wrap, and negative deltas.
- Mark the first sample as a baseline instead of inventing a rate.
- Do not assume a fixed CPU core count or memory layout.
- Avoid collecting expensive process data more frequently than necessary.

### 5.3 diskpilot — disk and directory explorer

#### MVP requirements

- List mounted volumes/filesystems with mount point, total, used, free, and usage percentage where available.
- Allow the user to choose a directory to scan.
- Show scan progress: files/directories visited, bytes accounted for, elapsed time, and errors.
- Display directories and files sorted by size.
- Navigate into directories and return to parents.
- Search names in the current scanned result.
- Show largest files and largest directories.
- Support human-readable and exact byte units.
- Export a completed scan summary to JSON.

#### Safe scanning behavior

- Read-only: never delete, move, modify, or truncate files.
- Do not follow symbolic links by default; make any future symlink-following mode explicit and loop-safe.
- Handle permission errors and disappearing files without crashing.
- Support cancellation at any point.
- Use bounded concurrency and bounded memory; do not keep every file's full metadata if the scan is extremely large unless needed for the selected view.
- Avoid scanning other mounted volumes unless the user explicitly opts in.
- On Windows, handle drive letters, volume paths, junctions, and reparse points safely.
- On macOS/Linux, handle mount points and symlinks safely.
- Clearly explain that reported sizes may differ from filesystem allocated space because of sparse files, compression, hard links, snapshots, and filesystem-specific behavior.

#### Later enhancements

- Compare two saved scans.
- Detect directory growth over time.
- Duplicate-file detection (hashing opt-in; avoid hashing huge files by default).
- Extension/type distribution.
- Inode usage where supported.
- Optional SMART health integration through platform-specific backends.

### 5.4 sockview — socket and connection inspector

#### MVP requirements

- List TCP and UDP sockets/connections where supported.
- Distinguish listening sockets from established or other connection states.
- Columns: protocol, local address, local port, remote address, remote port, state, PID, process name, user (when available).
- Filter by protocol, local/remote IP, port, PID, and process name.
- Sort by local port, remote address, state, or process.
- Inspect a selected row for detailed connection/process information.
- Refresh automatically and manually.
- Explain missing owner/PID fields when access is restricted.

#### Later enhancements

- Detect newly opened listening ports.
- Track connection-count changes.
- Highlight unusual state transitions.
- Export to CSV/JSON.
- Show process-to-connection mapping in the process detail view.

Do not label an arbitrary connection as malicious. This is an inspection tool, not an intrusion-detection verdict engine.

### 5.5 Local monitoring parity

Target the local monitoring functionality of [htop](https://htop.dev/) and [Glances](https://glances.readthedocs.io/en/latest/) across Windows, Linux, and macOS. Deliver these workflows in the Bubble Tea v2 TUI. The MVP milestones establish the foundation for parity, and the checklist below defines the full target.

| Area | Required monitoring workflows |
| --- | --- |
| Processes and threads | Search, filter, sort, choose columns, toggle threads and tree views, and inspect a selected process. Report CPU and memory, user, state, elapsed time, command line, I/O, and resource details such as open files and limits where exposed. Keep selection stable during refreshes. |
| Host resources | Show total and per-core CPU, load averages where defined, uptime, memory breakdown, swap, task counts, and bounded history graphs. Provide configurable meters and refresh intervals. |
| Storage | Show device throughput and I/O activity, filesystem and inode utilization where supported, watched folder usage, and locally available RAID and SMART health. |
| Network | Show interface traffic rates, errors and drops, IP information, local TCP/UDP connections, listening ports, and Wi-Fi metrics where available. |
| Hardware and workloads | Show available temperatures, fans, GPU and accelerator utilization, and local container, VM, and application resource summaries when a supported backend exposes them. These views are observational. |
| Local events | Record bounded local warning and critical events using configurable thresholds. Show the affected resource, severity, and time in the TUI. |

Verify each workflow by platform and record availability and permission requirements. Keep local monitoring usable when hardware, runtimes, or OS APIs differ. Use local read-only collectors, and keep dashboard settings, graph navigation, and process inspection keyboard-accessible.

---

## 6. CLI interface

The TUI is the primary experience, but provide a useful command-line entry point for scripting.

Suggested commands:

```text
syskit                         # launch overview TUI
syskit monitor                 # launch TUI focused on Monitor
syskit disk                    # launch TUI focused on Disk
syskit disk scan <path>        # scan a directory and print summary
syskit sockets                 # launch TUI focused on Sockets
syskit version                 # print version/build information
syskit completion <shell>      # optional shell completion
```

For non-interactive commands, support `--json` where practical. Never emit progress animations or terminal styling when stdout is not a terminal or JSON output is requested. Use Cobra only if it materially simplifies command handling; a small standard-library `flag`/`os.Args` parser is acceptable for a small command surface.

---

## 7. Technical architecture

### Architectural rules

- TUI packages must not call OS APIs directly.
- Collectors/services must not import Bubble Tea.
- Normalize platform data into project-owned domain types.
- Use context cancellation for all long-running work.
- Use bounded channels/queues and bounded worker pools.
- All data collection must be asynchronous relative to the UI update/render path.
- Keep data models immutable where practical; send snapshot messages into the Bubble Tea update loop.
- Protect shared state; avoid unbounded goroutine creation.

### Suggested package layout

```text
syskit/
├── cmd/syskit/main.go
├── internal/
│   ├── app/                 # command setup and application wiring
│   ├── domain/              # normalized types and capability states
│   ├── monitor/             # gopulse use cases and collectors
│   ├── disk/                # filesystem inventory and directory scanner
│   ├── sockets/             # socket listing and filtering
│   ├── platform/            # OS adapters and platform capability registry
│   ├── config/              # config loading, defaults, validation
│   └── tui/
│       ├── model.go
│       ├── update.go
│       ├── view.go
│       ├── components/
│       ├── screens/
│       └── styles/
├── testdata/
├── docs/
├── .github/workflows/
├── .goreleaser.yaml
├── go.mod
├── go.sum
├── README.md
├── LICENSE
└── PLAN.md
```

This is a suggested structure, not a requirement to create empty packages. Create packages when they contain real responsibilities.

### Core interfaces (illustrative)

Design small interfaces around capabilities rather than one giant platform interface. For example:

```go
type MonitorCollector interface {
    Snapshot(ctx context.Context) (MonitorSnapshot, error)
}

type FilesystemProvider interface {
    Volumes(ctx context.Context) ([]Volume, error)
}

type DirectoryScanner interface {
    Scan(ctx context.Context, root string, opts ScanOptions) (<-chan ScanEvent, error)
}

type SocketProvider interface {
    Connections(ctx context.Context, opts SocketQuery) ([]Connection, CapabilityStatus, error)
}
```

The final design may differ, but it must preserve testability and OS isolation.

### TUI state and messages

Use Bubble Tea's Elm-style `Init`, `Update`, and `View` architecture. Model messages should represent completed snapshots, scan progress, scan completion, errors, and user actions. Do not call blocking collectors from `View` or directly block `Update`.

Prefer the current maintained Bubble Tea major version and follow its official import path/API. Do not mix v1 and v2 APIs. Keep Bubble Tea version choice consistent across the app.

### Configuration

Suggested config path:

- Windows: `%AppData%/vanam/syskit/config.yaml` or an OS-appropriate user config directory.
- macOS: `~/Library/Application Support/vanam/syskit/config.yaml` or an OS-appropriate user config directory.
- Linux: `$XDG_CONFIG_HOME/vanam/syskit/config.yaml`, falling back to `~/.config/vanam/syskit/config.yaml`.

Prefer a Go OS config-directory helper rather than hand-building paths. Provide sensible defaults and a `syskit --config <path>` override.

Suggested settings:

```yaml
refresh_interval: 1s
theme: auto
show_per_core_cpu: true
size_unit: decimal
process_sort: cpu
scan:
  follow_symlinks: false
  cross_filesystems: false
  workers: 4
```

Validate config values and use safe defaults for invalid or missing settings.

---

## 8. Dependency guidance

Use the smallest stable set that covers the requirements. Candidate libraries (verify versions and APIs at implementation time):

- Bubble Tea for TUI state and event handling.
- Lip Gloss for styling.
- Bubbles for common TUI components where useful.
- `github.com/shirou/gopsutil/v4` for common cross-platform system/process metrics.
- `golang.org/x/sys` for targeted OS-specific APIs where needed.
- Cobra only if the CLI surface grows enough to justify it.
- `golang.org/x/term` or the TUI framework's terminal helpers for terminal detection if needed.

Avoid requiring CGO for the core System Tools executable unless a clearly justified feature needs it. Verify current library APIs and platform coverage; common metric availability is not identical on every OS.

---

## 9. Performance and reliability requirements

- Idle UI should not continuously spin or poll faster than configured.
- Default refresh rate: approximately 1 second for the main resource summary; use slower refreshes for expensive process/socket collection if needed.
- Directory scanner must be cancellable and must not spawn one goroutine per file.
- Use bounded result buffers and apply backpressure or safe aggregation.
- No data race warnings in tests (`go test -race ./...`) on supported CI runners where race builds are available.
- Application must recover from transient collection failures and keep other screens usable.
- Errors must include operation context without leaking sensitive command-line arguments or environment values into logs by default.

---

## 10. Testing strategy

### Unit tests

- Metric rate calculations and counter reset handling.
- Formatting helpers for bytes, rates, percentages, durations, and paths.
- Process sorting/filtering.
- Socket filtering and sorting.
- Directory scan aggregation, cancellation, symlinks, permissions, and disappearing files.
- Config defaults and validation.
- Capability-state rendering.

### Integration tests

- Run collectors on the host OS and assert structural correctness, not exact machine-specific values.
- Use temporary directories for filesystem scans.
- Use fake collectors for TUI model/update tests.
- Keep tests deterministic; avoid depending on the user's actual process list or network topology.

### CI matrix

- Windows amd64.
- Linux amd64.
- macOS arm64 or amd64 runner; add both where CI capacity allows.
- Cross-compile all six required OS/architecture combinations.
- Run `gofmt`, `go vet ./...`, `go test ./...`, and configured linting.

---

## 11. Milestones

### Milestone 0 — Repository foundation

- Initialize Go module, license, README, config, logging, version command.
- Add Bubble Tea app shell and navigation between placeholder screens.
- Add CI for native tests and cross-builds.
- Create `PLAN.md` and document platform approach.

**Exit criteria:** app launches on all three OSes and navigates between the five top-level screens.

### Milestone 1 — gopulse MVP

- System overview.
- CPU and memory metrics.
- Process table with sorting/filtering.
- Disk and network-interface summary.

**Exit criteria:** live metrics work natively on Windows/Linux/macOS; unsupported fields are explicit; fake collectors support deterministic UI tests.

### Milestone 2 — diskpilot MVP

- Mounted-volume table.
- Cancellable directory scanner.
- Directory navigation and largest-items view.
- JSON summary export.

**Exit criteria:** safe read-only scan works on all three OSes and handles permissions, symlinks, and cancellation without crashing.

### Milestone 3 — sockview MVP

- TCP/UDP connection table.
- PID/process enrichment where available.
- Filters, sorting, detail view, refresh.

**Exit criteria:** native connection collection works on all three OSes, and missing permissions/details are represented accurately.

### Milestone 4 — polish and release

- Settings/help, theme, keyboard accessibility.
- Performance profiling and bug fixes.
- Release workflow, checksums, archives, version metadata.
- README screenshots/GIF and platform installation instructions.

**Exit criteria:** tagged release artifacts for all required targets, tested on native runners, with documented limitations.

---

## 12. Acceptance criteria for v1

The v1 release is accepted when:

1. `syskit` launches into a working TUI on Windows, Linux, and macOS.
2. A user can switch between Overview, Monitor, Disk, Sockets, and Help/Settings.
3. The Monitor screen shows live CPU, memory, process, disk, and network-interface data wherever supported.
4. The Disk screen can scan a chosen directory, show progress, navigate results, and cancel safely.
5. The Sockets screen lists available TCP/UDP sockets and supports filtering/sorting.
6. The UI never blocks on filesystem scans or system collectors.
7. No unsupported value is displayed as a fabricated zero.
8. Process inspection, alerts, and other monitoring workflows are read-only and local.
9. The disk functionality is read-only.
10. The app builds for Windows/Linux/macOS amd64 and arm64, with native CI tests for all three operating systems.
11. README documents installation, permissions, known platform differences, build instructions, keyboard shortcuts, and screenshots.

---

## 13. README deliverables

The eventual README should include:

- Product summary and feature list.
- Screenshots or short terminal GIFs of each module.
- Supported OS/architecture matrix.
- Installation and build instructions.
- Permission notes and platform limitations.
- Keyboard shortcuts.
- Configuration options.
- Development and test commands.
- Roadmap and contribution instructions.

Do not claim identical access to every metric on all platforms. Document real support by capability.

---

## 14. Reference documentation

Check current versions and APIs before implementation:

- Bubble Tea: https://github.com/charmbracelet/bubbletea
- Bubble Tea package docs: https://pkg.go.dev/charm.land/bubbletea/v2
- gopsutil: https://pkg.go.dev/github.com/shirou/gopsutil/v4
- Go OS-specific files/build constraints: https://pkg.go.dev/cmd/go#hdr-Build_constraints
- GoReleaser build configuration: https://goreleaser.com/customization/builds/

**Final instruction:** prioritize a small, correct, native cross-platform MVP over a large collection of partially implemented features. Keep the three modules cohesive inside one `syskit` application.
