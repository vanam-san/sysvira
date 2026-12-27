#!/usr/bin/env bash
# Builds every release file into dist/. Run it in the toolchain image:
#   build/package.sh 1.0.0
set -euo pipefail
cd "$(dirname "$0")/.."
version="${1:?usage: build/package.sh VERSION}"
version="${version#v}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || { echo "Not a version: $version" >&2; exit 1; }
plain="${version%%-*}"
export VERSION="$version" GOFLAGS="${GOFLAGS:-} -buildvcs=false -trimpath"
flags="-s -w -X main.version=$version"
stage=.work/package
rm -rf "$stage"
mkdir -p "$stage/linux" "$stage/windows" "$stage/arm64" dist
rm -f dist/sysvira* dist/SHA256SUMS

echo "== frontend"
build/frontend.sh

echo "== binaries"
convert build/icon.png -define icon:auto-resize=256,64,48,32,16 "$stage/icon.ico"
printf '{"fixed":{"file_version":"%s","product_version":"%s"},"info":{"0409":{"FileVersion":"%s","ProductVersion":"%s","CompanyName":"vanam-san","FileDescription":"Sysvira","LegalCopyright":"Copyright (c) 2026 vanam-san","ProductName":"Sysvira"}}}\n' "$plain" "$plain" "$version" "$version" > "$stage/info.json"
syso=cmd/sysvira-desktop/resource_windows_amd64.syso
trap 'rm -f "$syso"' EXIT
wails3 generate syso -arch amd64 -icon "$stage/icon.ico" -manifest build/windows/app.manifest -info "$stage/info.json" -out "$syso" > /dev/null
GOOS=windows CGO_ENABLED=0 go build -tags production -ldflags "$flags -H windowsgui" -o "$stage/windows/sysvira-desktop.exe" ./cmd/sysvira-desktop &
GOOS=windows CGO_ENABLED=0 go build -ldflags "$flags" -o "$stage/windows/sysvira.exe" ./cmd/sysvira &
CGO_ENABLED=1 go build -tags production -ldflags "$flags" -o "$stage/linux/sysvira-desktop" ./cmd/sysvira-desktop &
CGO_ENABLED=0 go build -ldflags "$flags" -o "$stage/linux/sysvira" ./cmd/sysvira &
GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$flags" -o "$stage/arm64/sysvira" ./cmd/sysvira &
GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$flags" -o "$stage/arm64/sysvira.exe" ./cmd/sysvira &
for job in $(jobs -p); do wait "$job"; done

echo "== packages"
wails3 generate webview2bootstrapper -dir "$stage" > /dev/null
root="$PWD"
makensis -V2 -DVERSION="$version" -DVERSION4="$plain.0" -DROOT="$root" -DBIN="$root/$stage/windows" -DICON="$root/$stage/icon.ico" \
  -DWEBVIEW="$root/$stage/MicrosoftEdgeWebview2Setup.exe" -DOUTPUT="$root/dist/sysvira-$version-windows-amd64-setup.exe" build/windows/installer.nsi
for format in deb rpm; do
  wails3 tool package -name sysvira -format "$format" -config build/linux/nfpm.yaml -out "$stage" > /dev/null
  mv "$stage"/sysvira*."$format" "dist/sysvira-$version-linux-amd64.$format"
  for ARCH in amd64 arm64; do
    BIN="$stage/linux/sysvira"
    [ "$ARCH" = amd64 ] || BIN="$stage/arm64/sysvira"
    export ARCH BIN
    wails3 tool package -name sysvira-server -format "$format" -config build/linux/server.yaml -out "$stage" > /dev/null
    mv "$stage"/sysvira-server*."$format" "dist/sysvira-server-$version-linux-$ARCH.$format"
  done
done
cp LICENSE THIRD_PARTY_NOTICES.md "$stage/"
tar -czf "dist/sysvira-$version-linux-amd64.tar.gz" -C "$stage" LICENSE THIRD_PARTY_NOTICES.md -C linux sysvira sysvira-desktop
tar -czf "dist/sysvira-cli-$version-linux-arm64.tar.gz" -C "$stage" LICENSE THIRD_PARTY_NOTICES.md -C arm64 sysvira
zip -qj "dist/sysvira-$version-windows-amd64.zip" "$stage"/windows/*.exe LICENSE THIRD_PARTY_NOTICES.md
zip -qj "dist/sysvira-cli-$version-windows-arm64.zip" "$stage/arm64/sysvira.exe" LICENSE THIRD_PARTY_NOTICES.md
(cd dist && sha256sum -- sysvira* > SHA256SUMS && cat SHA256SUMS)
