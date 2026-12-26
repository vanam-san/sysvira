#!/usr/bin/env bash
# Runs every check that doesn't need a browser or a second operating system.
set -euo pipefail
cd "$(dirname "$0")/.."
echo "== format"
unformatted="$(gofmt -l cmd internal frontend/embed.go)"
[ -z "$unformatted" ] || { echo "Run gofmt on: $unformatted"; exit 1; }
build/frontend.sh
echo "== frontend"
(cd frontend && bunx prettier --check index.html src e2e ./*.ts ./*.json ./*.js && bunx eslint . --max-warnings 0 && bunx vitest run)
echo "== go"
go mod verify
go mod tidy -diff
go vet ./...
GOOS=windows CGO_ENABLED=0 go vet ./...
GOOS=js GOARCH=wasm go vet ./cmd/sysvira-web
go test -race ./...
govulncheck ./...
echo "== notices"
bun build/notices.mjs --check
