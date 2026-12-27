#!/bin/sh
# Removes the services with the program, but not on an upgrade. Data in
# /var/lib/sysvira stays. dpkg passes "remove" and rpm passes 0.
case "$1" in
  remove | 0)
    if [ -d /run/systemd/system ] && [ -x /usr/bin/sysvira ]; then
      /usr/bin/sysvira setup --remove >/dev/null 2>&1 || true
    fi
    ;;
esac
