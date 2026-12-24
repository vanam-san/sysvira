# Toolchain for Sysvira. Ubuntu 24.04 is the oldest supported Linux release, so
# binaries built here also run on newer Ubuntu and Fedora versions.
FROM node:26-trixie-slim AS node
FROM oven/bun:1.4.5 AS bun
FROM golang:1.26.12-trixie AS go
FROM ubuntu:26.04

COPY --from=node /usr/local/bin/node /usr/local/bin/node
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
COPY --from=go /usr/local/go /usr/local/go
RUN ln -s bun /usr/local/bin/bunx

ENV DEBIAN_FRONTEND=noninteractive \
    GOPATH=/go \
    GOTOOLCHAIN=local \
    PATH=/go/bin:/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        build-essential ca-certificates curl dbus-x11 fonts-dejavu-core fonts-inter git \
        file imagemagick libgtk-4-dev libwebkitgtk-6.0-dev librsvg2-bin nsis openbox pkg-config \
        xauth xdotool xvfb zip \
    && rm -rf /var/lib/apt/lists/*

RUN go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0 \
    && mv /go/bin/wails3 /usr/local/bin/wails3 \
    && go install golang.org/x/vuln/cmd/govulncheck@v1.10.0 \
    && mv /go/bin/govulncheck /usr/local/bin/govulncheck \
    && rm -rf /go /root/.cache/go-build

WORKDIR /work
