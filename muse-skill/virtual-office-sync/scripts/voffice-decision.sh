#!/usr/bin/env bash
# Request interactive Decision / Approval options from Commander UI
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

AGENT="${VOFFICE_AGENT_ID:-agent-1}"
TITLE=""
SUMMARY=""
OPTIONS=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --agent) AGENT="${2:-$AGENT}"; shift 2 ;;
    --title) TITLE="${2:-}"; shift 2 ;;
    --summary) SUMMARY="${2:-}"; shift 2 ;;
    --options) OPTIONS="${2:-}"; shift 2 ;;
    *) shift ;;
  esac
done

if [[ -z "$TITLE" || -z "$OPTIONS" ]]; then
  echo "Usage: $0 --title <title> --options \"Opt 1,Opt 2\" [--summary <text>] [--agent <slug>]" >&2
  exit 1
fi

PAYLOAD=$(python3 - "$AGENT" "$TITLE" "$SUMMARY" "$OPTIONS" <<'PY'
import json, sys
agent, title, summary, options_csv = sys.argv[1:5]
opts = [o.strip() for o in options_csv.split(",") if o.strip()]
print(json.dumps({
    "agent": agent,
    "title": title,
    "summary": summary,
    "options": opts,
}, ensure_ascii=False))
PY
)

curl -fsS --connect-timeout 2 --max-time 5 \
  -X POST "${VOFFICE_URL%/}/api/agent/decision" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD"
echo
