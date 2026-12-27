# Architecture

```mermaid
flowchart TB
  subgraph programs[Programs]
    desktop["cmd/sysvira-desktop<br>Wails window, tray, notifications"]
    cli["cmd/sysvira<br>terminal app, command line, hub, agent, setup"]
  end
  vue["frontend<br>Vue, shadcn-vue, uPlot"]
  tui["internal/tui<br>Bubble Tea screens"]
  engine["internal/engine<br>sampling, views, scans, reports, sample data"]
  subgraph collectors[Collectors]
    monitor["monitor<br>CPU, memory, processes, hardware"]
    sockets["sockets<br>TCP and UDP"]
    inventory["inventory<br>startup, services, tasks"]
    disk["disk<br>scans, duplicates, saved scans"]
    events["events<br>OS sources, rules, timeline"]
  end
  subgraph network[Hub and agents]
    agent["internal/agent<br>readings, answers, one hour of backlog"]
    hub["internal/hub<br>approval, history, alerts, people, web"]
    protocol["internal/protocol<br>keys, messages, limits, TLS"]
  end
  browser["Browser<br>frontend/src/hub"]
  database[("SQLite file")]
  setup["internal/setup<br>systemd and Windows services"]
  alerts["internal/alerts<br>open, acknowledged, resolved"]
  config["internal/config<br>settings file"]
  domain["internal/domain<br>states and event format"]
  os[("Windows or Linux")]

  vue <-->|generated bindings| desktop
  desktop --> engine
  cli --> engine
  cli --> tui
  cli --> agent & hub & setup
  desktop -->|status file, elevated changes| setup
  agent --> engine
  agent -->|TLS, outgoing only| hub
  agent & hub --> protocol
  hub --> alerts & database
  engine --> alerts
  browser <-->|HTTPS| hub
  desktop --> hublink["internal/hublink<br>pinned connection"]
  hublink -->|HTTPS| hub
  tui --> monitor & sockets & disk
  engine --> collectors
  engine --> config
  collectors --> domain
  collectors -->|read only| os
```

- **Sampling.** The engine runs each collector on its own timer. The next wait starts when a collector ends, so a slow one can't pile up. Views are read from the latest sample, so the interface never waits for the operating system.
- **Missing data.** Collectors return a `domain.Status` with each result. Optional numbers are pointers in Go and `null` in the interface, and are shown as "—".
- **Limits.** The chart history keeps 1,800 samples, the timeline 3,000 events and each process 60 samples. Disk scans use a fixed number of workers.
- **Events.** Two paths feed the timeline: the detector compares samples (processes, ports, drives, thresholds), and OS sources report changes directly (Windows Event Log and device notifications, or the systemd journal, D-Bus and udev).
- **Operating systems.** Files ending in `_windows.go` and `_linux.go` hold the platform code. The interfaces that both provide are small.
- **Tests.** `engine.Demo` is a full collector with invented data. The tests, screenshots and `--demo` use it. A `server` build of the desktop app lets a browser check every screen.

## Hub and agents

- **Identity.** The hub is its own certificate authority. A key holds the hub's address, its fingerprint and a secret, so an agent recognizes the right hub before it sends anything. After approval the agent gets its own certificate, which the hub checks on each request.
- **Direction.** Agents send a reading every 10 seconds and hold one waiting request open. The hub answers that request when someone opens a live list, and the agent sends the list only if it shares it. The hub has no other way to reach an agent.
- **History.** Readings are kept at several levels of detail, and old ones are joined into averages. Settings on the hub decide how long.
- **Alerts.** The desktop app and the hub use the same alert code. The hub adds "offline" and rules for single machines.
- **Rights.** On Linux both services run as the account `sysvira`. The agent may read all processes but write only its own folder. On Windows the hub runs as Local Service with an identity of its own, which alone opens its folder, and the agent runs as the system account, which Windows needs to measure traffic for each app.
- **Local management.** `sysvira hub` commands use the hub's web interface with a token from a file that only administrators can read.
- **Desktop app.** It carries its own copy of the hub screens. Their requests go through `internal/hublink`, which accepts only the trusted identity, reaches only `/api/` and keeps the session in memory. Setup writes the address and fingerprint of a local hub to `hub.json`, which everyone can read and only administrators can change.
- **Tests.** `hub run --demo` shows invented machines on this computer only. `build/services-test.sh` installs the real packages in containers and follows an agent from its key to its removal.
