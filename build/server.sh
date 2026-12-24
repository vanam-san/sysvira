#!/usr/bin/env bash
# Builds the app in server mode, which the browser checks use.
set -euo pipefail
cd "$(dirname "$0")/.."
build/frontend.sh
mkdir -p .work
CGO_ENABLED=0 go build -tags server -o .work/server ./cmd/sysvira-desktop
