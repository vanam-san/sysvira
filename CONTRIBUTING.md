# Contributing

Thanks for helping. For anything larger than a fix, open an issue first so we can agree on the approach.

## Ground rules

- Sysvira only reads. Changes that end processes, delete files, control services, capture packets or send data anywhere won't be accepted.
- A missing reading is never shown as zero. Return a status from `internal/domain` that says why it's missing.
- Never put command lines, environment values or other personal details in logs, reports or test data. Use the ranges reserved for documentation for IP addresses.

## Set up

Install Docker and [Task](https://taskfile.dev), then run:

```sh
task images   # build the toolchain and browser images, once
task check    # everything CI checks on Linux
task screens  # check every screen for accessibility and layout, and save screenshots to .work/shots
task screenshots  # the same, then refresh the README images
task web      # build the live demo into frontend/dist-web and check it in a browser
```

The terminal app needs only Go: `go run ./cmd/sysvira`. For the desktop app, build the interface with `build/frontend.sh`, then run `go run ./cmd/sysvira-desktop`. On Linux that needs the GTK 4 and WebKitGTK 6.0 development packages. Add `--demo` to use sample data.

## Where things are

| Folder | Contents |
| --- | --- |
| `cmd/sysvira`, `cmd/sysvira-desktop` | The two programs |
| `cmd/sysvira-web`, `frontend/src/web` | The live demo: the engine compiled to WebAssembly, with sample data and made-up files |
| `internal/monitor`, `sockets`, `inventory`, `events`, `disk` | Collectors. They don't know about either interface. |
| `internal/engine` | Samples the collectors and prepares the views |
| `internal/tui` | Terminal screens |
| `frontend` | Vue interface, built with shadcn-vue |
| `build` | Packaging, checks and icons |

Code for one operating system goes in `_windows.go` or `_linux.go` files. The `_js.go` files are stand-ins that let the live demo compile. `frontend/bindings` and `THIRD_PARTY_NOTICES.md` are generated, so change their source instead. After changing dependencies, run `bun build/notices.mjs` in the toolchain image.

## Pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org) for the title, such as `fix(disk): skip junctions`.
- Add a test for a fix or a new behaviour.
- Say which systems you tried it on. Add screenshots with sample data for visual changes.
- Add a line to the Unreleased section of `CHANGELOG.md` if people will notice the change.

## Release

1. Give the changelog section its version number, and run `task screens`. CI doesn't run the browser checks.
2. Push a tag such as `v1.0.0`. The workflow builds the files and opens a draft release.
3. Install the files from the draft on Windows, Ubuntu and Fedora. Open the window as a normal user, not root, with `LANG=C.UTF-8` as well as your own language. Then publish it.
