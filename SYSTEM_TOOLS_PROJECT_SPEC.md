# Sysvira specification

Sysvira is a read-only system monitor with a desktop app and a terminal app. It works on one computer by itself. People who have several can run a hub on their own network and connect the others as agents. It was planned as `syskit`. The [original brief](docs/original-specification.md) is kept for reference.

## Platforms

| System | Desktop app | Terminal app |
| --- | --- | --- |
| Windows 10 and 11 | amd64 | amd64, arm64 |
| Ubuntu 24.04 or newer | amd64 | amd64, arm64 |
| Current Fedora | amd64 | amd64, arm64 |

macOS is postponed. Write no macOS code.

## Principles

1. **Read-only.** Don't end processes, delete or change files, control services or capture packets.
2. **Yours.** No cloud features, telemetry or hosted accounts. A normal installation opens no network port. Only someone who sets up a hub or an agent sends readings anywhere, and only to that hub. Host name lookup is optional and off by default.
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
| Alerts | Open, acknowledged and resolved states, warning and critical limits, reminders, notes, and a test alert. Alerts resolve by themselves. |
| Startup | Read-only lists of startup apps, services and scheduled tasks |
| Reports and CLI | HTML and JSON reports, disk scans, sockets and live events, with `--json` output free of styling |

## Hub and agents

| Part | Required |
| --- | --- |
| Roles | One program. Setup asks for this computer only, hub or agent, or updates what is installed. |
| Connecting | A person creates a key on the hub. It expires, has a limited number of uses, and holds the hub's address and identity. The agent connects out to the hub over TLS and opens no port. |
| Approval | The hub shows who wants to connect with a six-digit code that must match on both sides. Nothing is read before a person accepts. A rejected agent stays blocked until someone unblocks it. |
| Access | Each agent has its own certificate, and removing it works at once. |
| Data | The agent decides what it shares: readings, app names, processes, connections, containers, services and events. App names are off by default. Command lines, file names and environment values are never sent. |
| Where to use it | The desktop app first, a browser second. Both show the same screens. The app trusts one hub at a time by its fingerprint and keeps the sign-in only in memory. |
| Control | The hub can't change anything on an agent, run commands there or update it. |
| Machines | Stacked history by app for CPU, memory, network and disk, over 1 hour, 24 hours, 7 days and 30 days, with every detail of the selected machine. Traffic that can't be matched to an app is shown as "Other". |
| Alerts | Rules for all machines, with other limits for one machine if needed. |
| People | Three levels: see, see and acknowledge, and everything. |
| Size | Tested with 50 agents on one hub. |

Out of scope: email and chat notifications, updating agents from the hub, disk scans on agents, and a hosted service.

A socket or event is never called malicious. Sysvira reports what it sees.

## Interface

- shadcn-vue components on every screen. Light, dark and system themes.
- The desktop app works from 900 by 600 pixels and the hub from 390 pixels wide. Both work with text at 200%.
- Full keyboard use, visible focus, reduced motion, and no meaning by colour alone.
- Tables stay smooth with 5,000 rows.
- Automated accessibility checks find no serious issues.
- The terminal app works from 80 by 24.

## Design

[doc/architecture.md](doc/architecture.md) shows the structure. Collectors never import Wails or Bubble Tea, and code for one operating system stays behind small interfaces and build tags.
