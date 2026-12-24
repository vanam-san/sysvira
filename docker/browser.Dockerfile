# Browser used by the accessibility checks and screenshots.
FROM oven/bun:1.4.5 AS bun
FROM debian:trixie-slim
COPY --from=bun /usr/local/bin/bun /usr/local/bin/bun
RUN ln -s bun /usr/local/bin/bunx \
    && apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates chromium curl fonts-inter fonts-dejavu-core procps \
    && rm -rf /var/lib/apt/lists/*
WORKDIR /work
