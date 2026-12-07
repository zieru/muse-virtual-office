#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

TARGET="x86_64-unknown-linux-musl"
VERSION="${1:-v0.1.0}"
PKG_NAME="muse-virtual-office-${VERSION}-x86_64-alpine-musl"

echo "==> Ensuring Rust target ${TARGET}"
rustup target add "${TARGET}"

echo "==> Building static release binary (${TARGET})"
cargo build --release --target "${TARGET}"

BIN_PATH="target/${TARGET}/release/muse-virtual-office"
if [[ ! -f "${BIN_PATH}" ]]; then
  BIN_PATH="$(cargo metadata --format-version 1 --no-deps | python3 -c 'import json,sys; print(json.load(sys.stdin)["target_directory"])')/${TARGET}/release/muse-virtual-office"
fi

if [[ ! -f "${BIN_PATH}" ]]; then
  echo "ERROR: Built binary not found." >&2
  exit 1
fi

mkdir -p dist/stage/"${PKG_NAME}"/public dist/stage/"${PKG_NAME}"/storage/app dist/stage/"${PKG_NAME}"/storage/logs
cp "${BIN_PATH}" dist/stage/"${PKG_NAME}"/muse-virtual-office
chmod +x dist/stage/"${PKG_NAME}"/muse-virtual-office

if command -v strip >/dev/null 2>&1; then
  strip dist/stage/"${PKG_NAME}"/muse-virtual-office || true
fi

cp public/virtual-office.html dist/stage/"${PKG_NAME}"/public/virtual-office.html
cp .env.example dist/stage/"${PKG_NAME}"/.env.example
cp README.md dist/stage/"${PKG_NAME}"/README.md
cp -r deploy dist/stage/"${PKG_NAME}"/deploy
cp -r muse-skill dist/stage/"${PKG_NAME}"/muse-skill

# Also keep a stripped standalone copy at a deterministic workspace path for release upload
mkdir -p dist/bin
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
