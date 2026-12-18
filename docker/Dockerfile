# ═══════════════════════════════════════════════════════════════
# Bunny-Trade single-container image
# Go backend serves both /api and the built frontend on :8080
# ═══════════════════════════════════════════════════════════════

ARG NODE_VERSION=20-alpine
ARG GO_VERSION=1.25-alpine
ARG ALPINE_VERSION=latest

# ── Frontend build ────────────────────────────────────────────
FROM node:${NODE_VERSION} AS web-builder
WORKDIR /build
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ── Backend build (independent of frontend → Go layer stays cached
#    when only web/ changes) ───────────────────────────────────
FROM golang:${GO_VERSION} AS backend-builder
RUN apk update && apk add --no-cache git make gcc g++ musl-dev
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=1 GOOS=linux \
    CGO_CFLAGS="-D_LARGEFILE64_SOURCE" \
    go build -trimpath -ldflags="-s -w" -o bunnytrade .

# ── Runtime ───────────────────────────────────────────────────
FROM alpine:${ALPINE_VERSION}
RUN apk update && apk add --no-cache ca-certificates tzdata sqlite
WORKDIR /app
COPY --from=backend-builder /app/bunnytrade .
COPY --from=web-builder /build/dist ./web/dist

ENV WEB_DIST_DIR=/app/web/dist
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=10s --start-period=60s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/api/health || exit 1

CMD ["./bunnytrade"]
