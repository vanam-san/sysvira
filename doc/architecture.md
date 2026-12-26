# Architecture

```mermaid
flowchart TB
  subgraph programs[Programs]
    desktop["cmd/sysvira-desktop<br>Wails window, tray, notifications"]
    cli["cmd/sysvira<br>terminal app and command line"]
    web["cmd/sysvira-web<br>live demo in WebAssembly, sample data only"]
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
  config["internal/config<br>settings file"]
  domain["internal/domain<br>states and event format"]
  os[("Windows or Linux")]

  vue <-->|generated bindings| desktop
  vue <-->|src/web/service.ts| web
  desktop --> engine
  web --> engine
  cli --> engine
  cli --> tui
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
- **Live demo.** `vite build --mode web` replaces the generated bindings with `frontend/src/web/service.ts`, which calls the engine compiled to WebAssembly in the same page. The collector is always `engine.Demo`. Disk scans run the real scanner on made-up files that `frontend/src/web/files.ts` keeps in memory. The `_js.go` files stand in for the platform code. Screens narrower than 620 px show the README tour and don't load the engine.
- **Tests.** `engine.Demo` is a full collector with invented data. The tests, screenshots and `--demo` use it. A `server` build of the desktop app lets a browser check every screen.
