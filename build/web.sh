#!/usr/bin/env bash
# Builds the live web demo into frontend/dist-web: web.sh [VERSION]
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p frontend/.wasm
wails3 generate bindings -ts -d frontend/bindings ./cmd/sysvira-desktop > /dev/null
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -X main.version=${1:-dev}" -o frontend/.wasm/sysvira.wasm ./cmd/sysvira-web
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" frontend/.wasm/
cd frontend
bun install --frozen-lockfile > /dev/null
bunx vue-tsc --build
bunx vite build --mode web --logLevel warn
cp ../THIRD_PARTY_NOTICES.md dist-web/third-party-notices.txt
