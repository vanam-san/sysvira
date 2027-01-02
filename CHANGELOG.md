# Changelog

This project follows [Semantic Versioning](https://semver.org). The release workflow uses the section for each version as its release notes.

## [2.0.1] - 2027-01-02

- The terminal app has a second protection against hidden terminal commands in the text it shows.
- On Windows, disk activity says which drives this account isn't allowed to read.
- Quitting the desktop app saves events and alerts before it signs out of a hub, so reopening it straight away doesn't lose any.
- Newer versions of the libraries that Sysvira is built with, including the window, tray and notification parts of the desktop app.

## [2.0.0] - 2026-12-27

- Hub and agents. One computer can be a hub that shows the others. Agents connect with a key from the hub, and a person accepts each one after comparing a code.
- The desktop app shows the hub next to this PC: machines, alerts, agents that want to connect, notifications and a tray entry. A browser works too, also on a phone.
- The app finds a hub on the same computer by itself. For another hub you compare its fingerprint once, and the app stops if that identity changes.
- Machine pages with stacked graphs by app over 1 hour to 30 days, and live processes, connections, containers, services and events.
- Alerts that are open, acknowledged or resolved, with reminders, a test alert, and limits for single machines on the hub.
- `sysvira setup` and new installer pages choose between this computer only, hub and agent, or update what is installed. `sysvira hub` and `sysvira agent` manage both from a terminal.
- `sysvira-server` packages without the desktop app, for AMD64 and ARM64.
- Settings show the connection to a hub and what this computer shares.
- [Instructions](https://github.com/vanam-san/sysvira/blob/master/INSTRUCTIONS.md) with pictures, from installing to uninstalling.

Known limits:

- Two agents in WSL on the same Windows computer can hold each other up when one restarts or is removed.
- A machine that was just accepted shows as offline until its first readings arrive.

## [1.0.0] - 2026-12-24

First release.

- Desktop app for Windows and Linux with Overview, Processes, Disk, Network, Events, Startup and Settings screens.
- Terminal app with Overview, Monitor, Disk and Sockets screens.
- Commands for disk scans, sockets, events and reports, with JSON output.
- Event timeline with rules and desktop notifications.
- Windows installer, `.deb` and `.rpm` packages, and portable archives.
