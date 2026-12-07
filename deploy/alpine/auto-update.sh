#!/usr/bin/env bash
# CLI Auto-update script for Virtual Office on Alpine Linux (OpenRC friendly)
set -euo pipefail

BIN_PATH="${VOFFICE_BIN_PATH:-/opt/virtual-office/muse-virtual-office}"
SERVICE_NAME="${VOFFICE_SERVICE_NAME:-virtual-office}"

if [[ ! -x "$BIN_PATH" ]]; then
  echo "[auto-update] Binary not found at $BIN_PATH" >&2
  exit 1
fi

BEFORE_VER="$("$BIN_PATH" app:version 2>/dev/null | tail -n1 | tr -d '\r' || echo "")"
echo "[auto-update] Current version: ${BEFORE_VER:-unknown}"

"$BIN_PATH" self-update

AFTER_VER="$("$BIN_PATH" app:version 2>/dev/null | tail -n1 | tr -d '\r' || echo "")"
if [[ -n "$AFTER_VER" && "$AFTER_VER" != "$BEFORE_VER" ]]; then
  if command -v rc-service >/dev/null 2>&1 && rc-service "$SERVICE_NAME" status >/dev/null 2>&1; then
    rc-service "$SERVICE_NAME" restart
    echo "[auto-update] Restarted OpenRC service $SERVICE_NAME ($BEFORE_VER -> $AFTER_VER)"
  fi
fi
