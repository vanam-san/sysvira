#!/usr/bin/env bash
# Starts the app with sample data and checks every screen in one theme, or
# records the README tour: run.sh light|dark [wide|narrow|app|desk|phone], or run.sh tour
# Set HOME to a folder that doesn't exist yet, such as /home/sam.
set -euo pipefail
cd "$(dirname "$0")/../.."
bash frontend/e2e/sample-home.sh "$HOME"
if [ "${2:-}" = desk ] || [ "${2:-}" = phone ]; then
  ./.work/sysvira hub run --demo > /tmp/hub.log 2>&1 &
  trap 'kill $!' EXIT
  for _ in $(seq 100); do curl -skf -o /dev/null https://localhost:8443 && break; sleep 0.2; done
  cd frontend
  HOME=/tmp bun e2e/hub.mjs https://localhost:8443 /work/.work/shots "$1" "$2"
  exit
fi
WAILS_SERVER_HOST=127.0.0.1 ./.work/server --demo > /tmp/server.log 2>&1 &
trap 'kill $!' EXIT
for _ in $(seq 50); do curl -sf -o /dev/null http://127.0.0.1:8080 && break; sleep 0.2; done
cd frontend
export HOME=/tmp
if [ "${1:-}" = tour ]; then
  bun e2e/tour.mjs http://127.0.0.1:8080 /work/.work/tour
  exit
fi
if [ "${2:-}" = app ]; then
  bun e2e/app.mjs http://127.0.0.1:8080 /work/.work/shots "$1"
  exit
fi
bun e2e/screens.mjs http://127.0.0.1:8080 /work/.work/shots "${1:-light}" "${2:-}"
[ "${2:-}" = narrow ] || bun e2e/scroll.mjs http://127.0.0.1:8080
