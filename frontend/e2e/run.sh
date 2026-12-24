#!/usr/bin/env bash
# Starts the app with sample data and checks every screen in one theme, or
# records the README tour: run.sh light|dark|tour
# Set HOME to a folder that doesn't exist yet, such as /home/sam.
set -euo pipefail
cd "$(dirname "$0")/../.."
bash frontend/e2e/sample-home.sh "$HOME"
WAILS_SERVER_HOST=127.0.0.1 ./.work/server --demo > /tmp/server.log 2>&1 &
trap 'kill $!' EXIT
for _ in $(seq 50); do curl -sf -o /dev/null http://127.0.0.1:8080 && break; sleep 0.2; done
cd frontend
export HOME=/tmp
if [ "${1:-}" = tour ]; then
  bun e2e/tour.mjs http://127.0.0.1:8080 /work/.work/tour
  exit
fi
bun e2e/screens.mjs http://127.0.0.1:8080 /work/.work/shots "${1:-light}"
bun e2e/scroll.mjs http://127.0.0.1:8080
