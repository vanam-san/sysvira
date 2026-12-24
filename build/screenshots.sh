#!/usr/bin/env bash
# Shrinks the captures that the README uses and joins the tour into one animation.
set -euo pipefail
cd "$(dirname "$0")/.."
for name in overview processes process-detail process-tree disk network events services settings; do
  for theme in light dark; do
    convert ".work/shots/$name-$theme.png" -strip -dither None -colors 256 "PNG8:docs/screenshots/$name-$theme.png" &
  done
done
convert -delay 100 -loop 0 .work/tour/*.png -quality 82 docs/screenshots/tour.webp &
for job in $(jobs -p); do wait "$job"; done
