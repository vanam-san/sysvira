# Sysvira specification

Sysvira is a local, read-only system monitor with a desktop app and a terminal app. It was planned as `syskit`. The [original brief](docs/original-specification.md) is kept for reference.

## Platforms

| System | Desktop app | Terminal app |
| --- | --- | --- |
| Windows 10 and 11 | amd64 | amd64, arm64 |
| Ubuntu 24.04 or newer | amd64 | amd64, arm64 |
| Current Fedora | amd64 | amd64, arm64 |

macOS is postponed. Write no macOS code.

## Principles

1. **Read-only.** Don't end processes, delete or change files, control services or capture packets.
2. **Local.** No cloud features, telemetry, accounts or remote agents. Host name lookup is optional and off by default.
3. **Honest data.** Each reading has one of these states: `available`, `partial`, `unsupported`, `permission_required` or `temporarily_unavailable`. A missing reading is never shown as zero. The first sample of a counter is a baseline, not a rate.
4. **No elevated rights needed.** Explain which feature needs which permission. Don't recommend running the whole app as administrator or root.
5. **Private by default.** Command lines stay hidden until someone asks. Reports leave out computer, user, network and file names.
6. **Light.** Collect in the background with cancellation, and limit workers, histories and events. The interface never waits for a collector.

## Features

| Area | Required |
| --- | --- |
| Overview | CPU, cores, memory, swap, network and disk charts, volumes, graphics, sensors, battery, disk health and containers, in an order people choose |
| Processes | Tree and list, search, sorting, columns, pinning, pause, threads, open files, limits, connections, events, and who uses a file |
| Disk | Volumes, cancellable scans, treemap, largest items, file types, duplicates, leftovers, search, scan comparison and export. Links, junctions and other mounted drives are skipped by default. |
| Network | TCP and UDP sockets with owners, new and closed connections, interface rates, errors and Wi-Fi signal |
| Events | Bounded timeline with search, filters, rules, notifications and export |
| Startup | Read-only lists of startup apps, services and scheduled tasks |
| Reports and CLI | HTML and JSON reports, disk scans, sockets and live events, with `--json` output free of styling |

A socket or event is never called malicious. Sysvira reports what it sees.

## Interface

- shadcn-vue components on every screen. Light, dark and system themes.
- Works from 900 by 600 pixels, and with text at 200%.
- Full keyboard use, visible focus, reduced motion, and no meaning by colour alone.
- Tables stay smooth with 5,000 rows.
- Automated accessibility checks find no serious issues.
- The terminal app works from 80 by 24.

## Design

[doc/architecture.md](doc/architecture.md) shows the structure. Collectors never import Wails or Bubble Tea, and code for one operating system stays behind small interfaces and build tags.
