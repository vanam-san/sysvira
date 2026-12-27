<div align="center">

<img src="build/icon.svg" width="96" alt="">

# Sysvira

**See what your computers are doing.** A read-only system monitor for Windows and Linux, for one machine or all of yours.

[![CI](https://github.com/vanam-san/sysvira/actions/workflows/ci.yml/badge.svg)](https://github.com/vanam-san/sysvira/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/vanam-san/sysvira)](https://github.com/vanam-san/sysvira/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-0f766e)](LICENSE)

**[Instructions](INSTRUCTIONS.md)** · **[Download](https://github.com/vanam-san/sysvira/releases/latest)** · **[Changelog](CHANGELOG.md)** · **[Contributing](CONTRIBUTING.md)** · **[Security](SECURITY.md)**

</div>

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/screenshots/overview-dark.png">
  <img alt="A tour of Sysvira: live charts, the process list, one process, a disk treemap, network connections and the event timeline" src="docs/screenshots/tour.webp">
</picture>

Sysvira shows processes, disk space, network connections, startup items and a timeline of what changed. It never ends processes, deletes files or changes services, and your data stays on your computer unless you connect it to your own hub. The name joins "system" with *vira*, "hero".

It comes as a desktop app, `sysvira-desktop`, and a terminal app, `sysvira`, which can also be a hub or an agent.

## What it does

- **Overview:** history charts for CPU, memory, network and disk, plus cards for cores, volumes, graphics, sensors, battery, disk health and containers. Choose which cards to show and in what order.
- **Processes:** tree and list views, search, sorting, columns and pinning. Open a process to see its history, threads, files, connections and events, or ask which program is using a file.
- **Disk:** a treemap of any folder, the largest files, file types, duplicates, empty folders, broken links, and a comparison of two scans.
- **Network:** every socket with its process, recently closed connections, interface traffic and errors.
- **Events:** a searchable timeline of processes, ports, drives, services, power, sign-ins and system log problems, with rules and desktop notifications.
- **Alerts:** open, acknowledged and resolved alerts for CPU, memory, disk space, battery, services and drive health.
- **Startup:** what runs at sign-in, services and scheduled tasks.
- **Reports:** an HTML or JSON summary without computer, user, network or file names.

When a reading isn't available, Sysvira says why instead of showing zero.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/process-tree-dark.png">
  <img alt="Processes shown as a tree" src="docs/screenshots/process-tree-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/disk-dark.png">
  <img alt="Disk: a treemap of a home folder next to a list of its contents" src="docs/screenshots/disk-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/events-dark.png">
  <img alt="Events: a timeline of what changed" src="docs/screenshots/events-light.png">
</picture>

## Watch several computers

One computer can be a **hub**. The others are **agents** that send it their readings. You open the hub in the desktop app under **Hub**, or in a browser, also on a phone.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-machine-dark.png">
  <img alt="One machine on the hub: CPU and memory as stacked graphs by app" src="docs/screenshots/app-machine-light.png">
</picture>

**[How to set up a hub and add agents](INSTRUCTIONS.md#set-up-a-hub)**, step by step with pictures. In short: choose Hub in the installer or run `sudo sysvira setup`, create a key, use it on the other computer, and accept that computer after comparing a six-digit code.

- Agents connect out to the hub and open no port. The hub listens on one port, 8443 unless you choose another.
- The hub can't change, run or update anything on an agent. To update an agent, run the new installer or package there.
- The administrator of each agent decides what it shares besides readings. Command lines and file names are never sent.
- The hub makes its own certificate, so browsers warn the first time. Compare the fingerprint that setup prints.
- Keep the hub on your own network or VPN. It isn't meant to face the internet.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/app-request-dark.png">
  <img alt="A computer asks to connect: compare its code, then accept or reject it" src="docs/screenshots/app-request-light.png">
</picture>

See it with sample machines: `sysvira hub run --demo`, then open `https://localhost:8443`.

<details>
<summary>More screenshots</summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/hub-machines-dark.png">
  <img alt="Hub: all machines with their CPU, memory, disk and open alerts" src="docs/screenshots/hub-machines-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/alerts-dark.png">
  <img alt="Alerts: open, acknowledged and resolved" src="docs/screenshots/alerts-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/overview-dark.png">
  <img alt="Overview: CPU, memory, network and disk charts, volumes, graphics and sensors" src="docs/screenshots/overview-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/process-detail-dark.png">
  <img alt="Details of one process" src="docs/screenshots/process-detail-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/network-dark.png">
  <img alt="Network: sockets and interfaces" src="docs/screenshots/network-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/services-dark.png">
  <img alt="Services and their state" src="docs/screenshots/services-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/settings-dark.png">
  <img alt="Settings: appearance, behaviour and event rules" src="docs/screenshots/settings-light.png">
</picture>

</details>

Every image is captured from the running app with its built-in sample data. Try it yourself with `sysvira-desktop --demo`.

## Install

Download a file from the [releases page](https://github.com/vanam-san/sysvira/releases). `SHA256SUMS` lists the checksums.

| System | File | Install |
| --- | --- | --- |
| Windows 10 or 11 | `sysvira-VERSION-windows-amd64-setup.exe` | Run it. It installs for your account. Only a hub or agent needs administrator rights, for its service. |
| Ubuntu 24.04 or newer | `sysvira-VERSION-linux-amd64.deb` | `sudo apt install ./sysvira-VERSION-linux-amd64.deb` |
| Fedora | `sysvira-VERSION-linux-amd64.rpm` | `sudo dnf install ./sysvira-VERSION-linux-amd64.rpm` |
| Linux without a desktop | `sysvira-server-VERSION-linux-amd64.deb` or `.rpm`, also for ARM64 | Like above. It has the terminal app, the hub and the agent. |

**[The instructions](INSTRUCTIONS.md)** show each step with pictures, and how to update, uninstall and solve common problems.

The files aren't code-signed, so Windows SmartScreen may warn you the first time. There are also portable archives, and ARM64 builds of the terminal app.

## What works where

| | Windows | Linux |
| --- | --- | --- |
| Processes, CPU, memory, disks, network | Yes | Yes |
| Another user's process details | Limited without administrator rights | Limited without root |
| Graphics use | Yes | Depends on the driver |
| Temperatures and fans | Usually needs administrator rights | Depends on the hardware |
| Disk health | Healthy, warning or failing | Depends on the drive and your rights |
| System log | System and Application logs. The Security log isn't read. | Journal. Seeing all of it needs the `systemd-journal` group. |
| Sleep, sign-in and device events | Yes | Needs systemd and udev |
| Containers | Docker or Podman | Docker or Podman |
| Network traffic of each app | Needs administrator rights, which the agent service has. TCP only. | TCP only. Other users' apps need root or the agent service. |
| Tray icon | Yes | Needs AppIndicator support. Ubuntu has it, and GNOME on Fedora needs an extension. |

Processes and connections that live for less than a few seconds can be missed, because Sysvira compares snapshots. macOS isn't supported.

If you turn on "Keep running in the tray" and your desktop has no tray, start Sysvira again to bring the window back.

## Keyboard shortcuts

| Desktop app | |
| --- | --- |
| <kbd>Ctrl</kbd>+<kbd>K</kbd> | Find a screen, action or process |
| <kbd>Alt</kbd>+<kbd>1</kbd> to <kbd>8</kbd> | Switch screens |
| <kbd>/</kbd> | Filter the current list |
| <kbd>↑</kbd> <kbd>↓</kbd> <kbd>Enter</kbd> | Move through a table and open a row |
| <kbd>Ctrl</kbd>+<kbd>B</kbd> | Collapse the sidebar |

In the terminal app, <kbd>1</kbd> to <kbd>4</kbd> switch between Overview, Monitor, Disk and Sockets, <kbd>?</kbd> opens help and <kbd>q</kbd> quits. On Monitor, <kbd>/</kbd> filters, <kbd>s</kbd> changes the sorting and <kbd>Enter</kbd> opens a process. Use a terminal of at least 80 by 24.

## Command line

```sh
sysvira                               # open the terminal app
sysvira disk scan --json ~/Downloads  # measure a folder
sysvira sockets list                  # list network sockets
sysvira events --json                 # print events until Ctrl+C
sysvira report                        # print a report without personal details
sysvira setup                         # make this computer a hub or agent, or update it
sysvira hub                           # list the commands for a hub
sysvira hub key create                # make a key that lets one computer connect
sysvira agent status                  # show the connection to the hub
```

## Settings

Change settings in the app, or edit `config.yaml` while Sysvira is closed. It lives in `%AppData%\vanam\sysvira` on Windows and `~/.config/vanam/sysvira` on Linux, next to the timeline and saved scans. Use `--config FILE` for another file.

```yaml
refresh_interval: 1s
theme: system            # system, light or dark
units: binary            # binary (GiB) or decimal (GB)
notifications: true
resolve_hosts: false
watch_folders:
  - /home/sam/Downloads
rules:
  high_cpu: { enabled: true, notify: true, threshold: 90, seconds: 60 }
```

## Privacy

- Sysvira has no account, telemetry, update check or cloud feature.
- Only a computer that you set up as an agent sends readings, and only to the hub whose key you pasted, after someone accepted it there.
- The only optional network use is looking up host names, which is off by default. It sends the addresses you connect to in DNS queries.
- Command lines can contain passwords, so they stay hidden until you ask for one. They're never saved or put in reports.
- The timeline keeps up to 3,000 events on your computer. You can clear it at any time.
- File exports of scans and events do contain names and paths. Check them before you share them.

## Build it

You need Docker and [Task](https://taskfile.dev). The toolchain runs in containers, so nothing else is installed.

```sh
task images                  # once
task check                   # lint, types, tests and vulnerability checks
task screenshots             # refresh the images on this page
task package VERSION=2.0.0   # build all release files into dist/
```

[CONTRIBUTING.md](CONTRIBUTING.md) explains the code and how to run the app during development. [doc/architecture.md](doc/architecture.md) shows how the parts fit together.

## Next

- ARM64 desktop packages
- Signed Windows files
- RAID status

Ideas and bug reports are welcome in [issues](https://github.com/vanam-san/sysvira/issues).

## License

[MIT](LICENSE) © 2026 [vanam-san](https://github.com/vanam-san). Sysvira is built with [Wails](https://wails.io), [Vue](https://vuejs.org), [shadcn-vue](https://www.shadcn-vue.com), [gopsutil](https://github.com/shirou/gopsutil) and [Bubble Tea](https://github.com/charmbracelet/bubbletea). See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
