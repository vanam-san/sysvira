#!/usr/bin/env bash
# Generates the bindings and builds the interface into frontend/dist.
set -euo pipefail
cd "$(dirname "$0")/.."
wails3 generate bindings -ts -d frontend/bindings ./cmd/sysvira-desktop > /dev/null
cd frontend
bun install --frozen-lockfile > /dev/null
bunx vue-tsc --build
bunx vite build --logLevel error
touch dist/.gitkeep
