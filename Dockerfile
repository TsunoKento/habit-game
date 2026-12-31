# syntax=docker/dockerfile:1

# ── Stage 1: Web dependencies ───────────────────────────
FROM node:24-bookworm-slim AS web-deps

WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund

# ── Stage 2: Web build ──────────────────────────────────
FROM web-deps AS web

COPY web/ ./
RUN npm run build

# ── Stage 3: Go build ───────────────────────────────────
FROM golang:1.26.1 AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
COPY --from=web /src/web/dist ./web/dist

RUN CGO_ENABLED=1 GOOS=linux \
    go build -ldflags="-s -w" -o /out/app ./cmd/app/

# ── Stage 4: Dev (hot-reload) ───────────────────────────
FROM builder AS dev
ARG AIR_VERSION=v1.64.5
RUN go install github.com/air-verse/air@${AIR_VERSION}
CMD ["air"]

# ── Stage 5: Runtime ────────────────────────────────────
FROM debian:bookworm-slim AS runtime

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        libsqlite3-0 \
    && rm -rf /var/lib/apt/lists/*

RUN useradd -u 1000 -m appuser \
    && mkdir -p /data \
    && chown appuser:appuser /data

COPY --from=builder /out/app /usr/local/bin/app

USER appuser

VOLUME ["/data"]

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/app"]
