#!/usr/bin/env bash
# Creates a made-up home folder so disk screenshots never show real files.
set -euo pipefail
home="${1:?usage: sample-home.sh FOLDER}"
[ ! -e "$home" ] || { echo "$home already exists" >&2; exit 1; }
make() { mkdir -p "$(dirname "$home/$1")" && truncate -s "$2" "$home/$1"; }
make Videos/holiday-2025.mp4 3800M
make Videos/garden-timelapse.mp4 2100M
make Videos/birthday.mov 1400M
make Projects/atlas/node_modules/.cache/bundle.pack 820M
make Projects/atlas/dist/app.js 46M
make Projects/atlas/data/tiles.db 1300M
make Projects/notes/index.md 14K
make Projects/render/scene.blend 690M
make Projects/render/textures/oak.exr 310M
make Projects/render/textures/stone.exr 280M
make Downloads/ubuntu-24.04-desktop-amd64.iso 5900M
make Downloads/fonts.zip 88M
make Downloads/report-final.pdf 6M
make Pictures/2024/raw/IMG_0412.dng 61M
make Pictures/2024/raw/IMG_0413.dng 63M
make Pictures/2025/album.psd 940M
make Music/live-set.flac 720M
make Music/demos/idea-01.wav 210M
make VMs/fedora.qcow2 7400M
make Documents/tax-2025.pdf 3M
touch -d '2 years ago' "$home/VMs/fedora.qcow2" "$home/Music/live-set.flac"
for f in Pictures/2024/export.png Documents/export-copy.png; do head -c 3000000 /dev/zero | tr '\0' 'v' > "$home/$f"; done
mkdir -p "$home/Projects/old-idea" "$home/Documents/Empty"
ln -s /nowhere "$home/Documents/broken-link"
