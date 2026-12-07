#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

VERSION="${1:-v0.4.0}"
PKG_NAME="muse-virtual-office-${VERSION}-x86_64-alpine-musl"

echo "==> Building static Go binary for Alpine Linux x86_64 (${VERSION})"
mkdir -p dist/stage/"${PKG_NAME}"/public dist/stage/"${PKG_NAME}"/storage/app dist/stage/"${PKG_NAME}"/storage/logs dist/bin

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
  -trimpath \
  -ldflags="-s -w -X main.Version=${VERSION}" \
  -o dist/stage/"${PKG_NAME}"/muse-virtual-office \
  .

chmod +x dist/stage/"${PKG_NAME}"/muse-virtual-office
cp public/virtual-office.html dist/stage/"${PKG_NAME}"/public/virtual-office.html
cp .env.example dist/stage/"${PKG_NAME}"/.env.example
cp README.md dist/stage/"${PKG_NAME}"/README.md
cp -r deploy dist/stage/"${PKG_NAME}"/deploy
cp -r muse-skill dist/stage/"${PKG_NAME}"/muse-skill

cp dist/stage/"${PKG_NAME}"/muse-virtual-office dist/bin/muse-virtual-office-x86_64-alpine-musl
chmod +x dist/bin/muse-virtual-office-x86_64-alpine-musl

tar -C dist/stage -czf "dist/${PKG_NAME}.tar.gz" "${PKG_NAME}"
(
  cd dist
  sha256sum "${PKG_NAME}.tar.gz" "bin/muse-virtual-office-x86_64-alpine-musl" > SHA256SUMS.txt
)

rm -rf dist/stage

echo "==> Static binary verification:"
file dist/bin/muse-virtual-office-x86_64-alpine-musl
ldd dist/bin/muse-virtual-office-x86_64-alpine-musl || true
ls -lh "dist/${PKG_NAME}.tar.gz" dist/bin/muse-virtual-office-x86_64-alpine-musl dist/SHA256SUMS.txt
