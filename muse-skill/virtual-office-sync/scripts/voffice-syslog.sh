#!/usr/bin/env bash
# Send or read Floating System Logs (isolated from Manager LLM inbox) for Virtual Office
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

SOURCE="${VOFFICE_AGENT_ID:-supervisor}"
LEVEL="info"
MESSAGE=""
READ_MODE="false"
LIMIT="30"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --source) SOURCE="${2:-$SOURCE}"; shift 2 ;;
    --level) LEVEL="${2:-info}"; shift 2 ;;
    --message) MESSAGE="${2:-}"; shift 2 ;;
    --read) READ_MODE="true"; shift ;;
    --limit) LIMIT="${2:-30}"; shift 2 ;;
    *) shift ;;
  esac
done

if [[ "$READ_MODE" == "true" ]]; then
  curl -fsS --connect-timeout 2 --max-time 5 \
    -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
    "${VOFFICE_URL%/}/api/agent/system-logs?limit=${LIMIT}"
  echo
  exit 0
fi

if [[ -z "$MESSAGE" ]]; then
  echo "Usage: $0 --message <text> [--source <name>] [--level info|warn|error] | --read [--limit 30]" >&2
  exit 1
fi

PAYLOAD=$(python3 - "$SOURCE" "$LEVEL" "$MESSAGE" <<'PY'
import json, sys
source, level, message = sys.argv[1:4]
print(json.dumps({"source": source, "level": level, "message": message}, ensure_ascii=False))
PY
)

curl -fsS --connect-timeout 2 --max-time 5 \
  -X POST "${VOFFICE_URL%/}/api/agent/system-log" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD"
echo
