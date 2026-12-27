# Building Sysvira

Read [SYSTEM_TOOLS_PROJECT_SPEC.md](SYSTEM_TOOLS_PROJECT_SPEC.md) before changing code. It defines the product and its platforms. There are two programs that share one set of collectors: `sysvira-desktop` (Wails v3 with Vue and shadcn-vue) and `sysvira` (Bubble Tea v2 terminal app, command line, hub and agent).

## Local monitoring parity

- Target the local monitoring capabilities of both htop and Glances. Prioritize htop-style process and thread inspection and Glances-style system-wide visibility, graphs, and local alerts. 
- Run collectors asynchronously behind interfaces and keep histories and alerts bounded.
- Keep monitoring read-only. Cloud integrations, hosted telemetry, process control, and automated remediation are out of scope. Document platform and permission gaps explicitly and verify native collector behavior before claiming parity.

## Hub and agents

- A normal installation opens no port and contacts nothing. Only the hub and agent roles use the network.
- Agents connect out to the hub. Never add a way for the hub to change, run or update something on an agent.
- The desktop app is the main place to use a hub, and the browser comes second. Both share `frontend/src/hub`, so check changes there in both.
- The agent decides what it shares and enforces it. Never send command lines, environment values or file names.
- Send nothing before a person accepts the agent. Store only hashes of keys, passwords and session tokens, and never log them.
- Treat everything an agent sends as untrusted: limit sizes and counts, and clean text before storing it.

## Start here

- The Go module is `github.com/vanam-san/sysvira`. Supported systems are Windows, Ubuntu 24.04 or newer, and current Fedora. Write no macOS code.
- Read `doc/architecture.md` for the structure and `docs/sysvira-plan.md` for what is finished and still unverified.
- Use shadcn-vue components for every desktop screen. Check official documentation before changing dependencies, and pin exact versions.
- `frontend/bindings` and `THIRD_PARTY_NOTICES.md` are generated. Change their source and run `build/frontend.sh` or `bun build/notices.mjs`.

## Implementation constraints

- Keep executable wiring under `cmd` and implementation behind `internal` packages as they acquire responsibilities. Keep OS calls behind small, testable collector interfaces, isolate platform code with build tags or dedicated packages, and normalize data before passing it to an interface.
- Keep collection and scans asynchronous and cancellable. Bound concurrency and result buffers, keep the UI responsive during failures, and distinguish valid zero values from missing data. Use the capability states in the specification and treat the first counter sample as a baseline.
- Keep disk scans read-only and handle disappearing entries and permission errors. Skip symlinks, Windows junctions, and other mounted filesystems by default.
- Keep diagnostics free of sensitive command-line arguments and environment values by default. Keep non-interactive JSON output free of terminal styling and progress animations.

## Build and verify

Everything runs in the toolchain image from `docker/Dockerfile`. See `Taskfile.yml`.

```sh
task check     # formatting, lint, types, tests with the race detector, vulnerabilities, notices
task screens   # every desktop screen in both themes: accessibility, layout, scrolling
task package VERSION=1.0.0
```

Use fake collectors for deterministic interface tests and temporary directories for scanner tests. Use `--demo` for screenshots, never real data. A cross-build doesn't prove that a collector works, so also run the Go tests natively on Windows and launch the desktop app on each system you changed.

CI runs `task check` on Linux and the Go tests on Windows. It doesn't run `task screens`, so run that yourself after interface changes. Pushing a version tag opens a draft release that a person publishes. After a change, report changed files, checks run and known limitations, and refresh the affected files in `doc/`.
