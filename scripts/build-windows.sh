#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

echo "[1/3] Building WebUI bundle (web/dist)..."
if command -v npm >/dev/null 2>&1; then
  (cd web && npm ci --no-audit --no-fund && npm run build)
elif command -v docker >/dev/null 2>&1; then
  docker run --rm -v "$ROOT_DIR/web:/app" -v nofx-web-nm:/app/node_modules -w /app node:20-alpine sh -c "npm ci --no-audit --no-fund && npm run build"
else
  echo "ERROR: neither npm nor docker is available to build web/dist" >&2
  exit 1
fi

mkdir -p dist
echo "[2/3] Cross-compiling standalone Windows binary (dist/nofxold.exe)..."
if command -v go >/dev/null 2>&1; then
  CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags embed_web -trimpath -ldflags="-H=windowsgui -s -w" -o dist/nofxold.exe .
elif command -v docker >/dev/null 2>&1; then
  docker run --rm -v "$ROOT_DIR:/app" -v nofx-go-mod:/go/pkg/mod -w /app golang:1.25-alpine \
    sh -c 'CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags embed_web -trimpath -ldflags="-H=windowsgui -s -w" -o dist/nofxold.exe .'
else
  echo "ERROR: neither go nor docker is available to build dist/nofxold.exe" >&2
  exit 1
fi

echo "[3/3] Generating SHA-256 checksum..."
if command -v sha256sum >/dev/null 2>&1; then
  (cd dist && sha256sum nofxold.exe > nofxold.exe.sha256)
elif command -v shasum >/dev/null 2>&1; then
  (cd dist && shasum -a 256 nofxold.exe > nofxold.exe.sha256)
fi

rm -rf "$ROOT_DIR/web/dist"
ls -lh dist/nofxold.exe dist/nofxold.exe.sha256 2>/dev/null || ls -lh dist/nofxold.exe
