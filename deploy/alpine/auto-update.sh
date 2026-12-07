#!/usr/bin/env bash
# Auto-update script for Virtual Office on Alpine Linux (OpenRC / cron friendly)
set -euo pipefail

REPO="${VOFFICE_GITHUB_REPO:-zieru/muse-virtual-office}"
BIN_PATH="${VOFFICE_BIN_PATH:-/usr/local/bin/muse-virtual-office}"
SERVICE_NAME="${VOFFICE_SERVICE_NAME:-muse-virtual-office}"
ASSET_NAME="muse-virtual-office-x86_64-alpine-musl"

if [[ ! -x "$BIN_PATH" ]]; then
  echo "[auto-update] Binary not found at $BIN_PATH" >&2
  exit 1
fi

CURRENT_RAW="$("$BIN_PATH" --version 2>/dev/null || echo "0.0.0")"
CURRENT_VER="$(echo "$CURRENT_RAW" | awk '{print $NF}' | sed 's/^v//')"

LATEST_JSON="$(curl -fsSL -H "User-Agent: virtual-office-auto-update" "https://api.github.com/repos/${REPO}/releases/latest")"
LATEST_TAG="$(echo "$LATEST_JSON" | grep -oE '"tag_name"\s*:\s*"[^"]+"' | head -n1 | cut -d'"' -f4)"
LATEST_VER="${LATEST_TAG#v}"

if [[ -z "$LATEST_VER" ]]; then
  echo "[auto-update] Could not determine latest release tag from GitHub" >&2
  exit 1
fi

if [[ "$CURRENT_VER" == "$LATEST_VER" ]]; then
  echo "[auto-update] Already up to date (v${CURRENT_VER})"
  exit 0
fi

echo "[auto-update] Updating v${CURRENT_VER} -> v${LATEST_VER}..."
TMP_BIN="${BIN_PATH}.tmp.$$"
DOWNLOAD_URL="https://github.com/${REPO}/releases/download/${LATEST_TAG}/${ASSET_NAME}"

curl -fsSL -L "$DOWNLOAD_URL" -o "$TMP_BIN"
chmod +x "$TMP_BIN"

# Verify binary executes cleanly before replacing
"$TMP_BIN" --version >/dev/null

mv -f "$TMP_BIN" "$BIN_PATH"
"$BIN_PATH" migrate --force

if command -v rc-service >/dev/null 2>&1 && rc-service "$SERVICE_NAME" status >/dev/null 2>&1; then
  rc-service "$SERVICE_NAME" restart
  echo "[auto-update] Restarted OpenRC service $SERVICE_NAME"
fi

echo "[auto-update] Successfully updated to v${LATEST_VER}"
