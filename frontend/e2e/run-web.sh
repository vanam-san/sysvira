#!/usr/bin/env bash
# Serves the web demo from dist-web and checks it, including every screen in
# both themes. Build it first with build/web.sh.
set -euo pipefail
cd "$(dirname "$0")/.."
export HOME=/tmp
bun e2e/serve.mjs dist-web 8081 &
server=$!
trap 'kill $server' EXIT
url=http://127.0.0.1:8081/sysvira/
for _ in $(seq 50); do curl -sf -o /dev/null "$url" && break; sleep 0.2; done
bun e2e/web.mjs "$url" /work/.work/web
# The two themes don't share anything, so they run together.
bun e2e/screens.mjs "$url" /work/.work/web light > /tmp/light.log & light=$!
bun e2e/screens.mjs "$url" /work/.work/web dark > /tmp/dark.log & dark=$!
failed=0
wait $light || failed=1
wait $dark || failed=1
echo "== light"; cat /tmp/light.log
echo "== dark"; cat /tmp/dark.log
exit $failed
