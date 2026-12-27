# Contributing

Thanks for helping. For anything larger than a fix, open an issue first so we can agree on the approach.

## Ground rules

- Sysvira only reads. Changes that end processes, delete files, control services, capture packets, let a hub control an agent or send data anywhere except to a person's own hub won't be accepted.
- A missing reading is never shown as zero. Return a status from `internal/domain` that says why it's missing.
- Never put command lines, environment values or other personal details in logs, reports or test data. Use the ranges reserved for documentation for IP addresses.

## Set up

Install Docker and [Task](https://taskfile.dev), then run:

```sh
task images   # build the toolchain and browser images, once
task check    # everything CI checks on Linux
task screens  # check every screen for accessibility and layout, and save screenshots to .work/shots
task services VERSION=0.0.0  # after task package: install a hub and agents in containers
task screenshots  # the same as task screens, then refresh the README images
```

The terminal app needs only Go: `go run ./cmd/sysvira`. For the desktop app, build the interface with `build/frontend.sh`, then run `go run ./cmd/sysvira-desktop`. On Linux that needs the GTK 4 and WebKitGTK 6.0 development packages. Add `--demo` to use sample data.

## Where things are

| Folder | Contents |
| --- | --- |
| `cmd/sysvira`, `cmd/sysvira-desktop` | The two programs |
| `internal/monitor`, `sockets`, `inventory`, `events`, `disk` | Collectors. They don't know about either interface. |
| `internal/engine` | Samples the collectors and prepares the views |
| `internal/hub`, `agent`, `protocol` | Hub, agent and what they say to each other |
| `internal/alerts`, `apps` | Alert states and use by app |
| `internal/setup` | Installs the services |
| `internal/tui` | Terminal screens |
| `frontend` | Vue interfaces, built with shadcn-vue. The hub's is in `src/hub`. |
| `build` | Packaging, checks and icons |

Code for one operating system goes in `_windows.go` or `_linux.go` files. `frontend/bindings` and `THIRD_PARTY_NOTICES.md` are generated, so change their source instead. After changing dependencies, run `bun build/notices.mjs` in the toolchain image.

## Pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org) for the title, such as `fix(disk): skip junctions`.
- Add a test for a fix or a new behaviour.
- Say which systems you tried it on. Add screenshots with sample data for visual changes.
- Update `INSTRUCTIONS.md` when a step for users changes.
- Add a line to the Unreleased section of `CHANGELOG.md` if people will notice the change.

## Release

1. Give the changelog section its version number, and run `task screens`, `task package` and `task services`. CI doesn't run these checks. `SYSVIRA_LOAD=1 go test ./internal/hub -run TestManyAgents` tries 50 agents.
2. Push a tag such as `v1.0.0`. The workflow builds the files and opens a draft release.
3. Install the files from the draft on Windows, Ubuntu and Fedora. Open the window as a normal user, not root, with `LANG=C.UTF-8` as well as your own language. Set up a hub and an agent on Windows, and check that an update keeps them. Then publish it.
