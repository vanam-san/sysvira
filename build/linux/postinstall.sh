#!/bin/sh
# Services that sysvira setup created keep running the old program after an
# upgrade until they restart. Nothing is started that wasn't running.
if [ -d /run/systemd/system ]; then
  systemctl try-restart sysvira-hub.service sysvira-agent.service >/dev/null 2>&1 || true
fi
