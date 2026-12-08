#!/usr/bin/env bash
# Record or list USD revenue / bounty events for Virtual Office v0.5.0
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

AGENT="${VOFFICE_AGENT_ID:-agent-1}"
TITLE=""
AMOUNT=""
STATUS="earned"
SOURCE=""
NOTES=""
LIST_MODE="false"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --agent) AGENT="${2:-$AGENT}"; shift 2 ;;
    --title) TITLE="${2:-}"; shift 2 ;;
    --amount) AMOUNT="${2:-}"; shift 2 ;;
    --status) STATUS="${2:-earned}"; shift 2 ;;
    --source) SOURCE="${2:-}"; shift 2 ;;
    --notes) NOTES="${2:-}"; shift 2 ;;
    --list) LIST_MODE="true"; shift ;;
    *) shift ;;
  esac
done

ENDPOINT="${VOFFICE_URL%/}/api/agent/revenue"

if [[ "$LIST_MODE" == "true" ]]; then
  curl -fsS --connect-timeout 2 --max-time 5 \
    -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
    "${ENDPOINT}?agent=${AGENT}"
  echo
  exit 0
fi

if [[ -z "$TITLE" || -z "$AMOUNT" ]]; then
  echo "Usage: $0 --title <bounty_name> --amount <usd> [--agent <slug>] [--status earned|potential] [--source <src>] [--notes <txt>] | --list" >&2
  exit 1
fi

PAYLOAD=$(python3 - "$AGENT" "$TITLE" "$AMOUNT" "$STATUS" "$SOURCE" "$NOTES" <<'PY'
import json, sys

agent, title, amount, status, source, notes = sys.argv[1:7]
print(json.dumps({
    "agent": agent,
    "title": title,
    "amount_usd": float(amount),
    "status": status,
    "source": source,
    "notes": notes,
}, ensure_ascii=False))
PY
)

curl -fsS --connect-timeout 2 --max-time 5 \
  -X POST "$ENDPOINT" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD"
echo
