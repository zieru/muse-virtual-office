#!/usr/bin/env bash
# Save or search AI research findings in Virtual Office v0.5.0
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

AGENT="${VOFFICE_AGENT_ID:-agent-1}"
TOPIC=""
SUMMARY=""
TAGS=""
SOURCE_URL=""
QUERY=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --agent) AGENT="${2:-$AGENT}"; shift 2 ;;
    --topic) TOPIC="${2:-}"; shift 2 ;;
    --summary) SUMMARY="${2:-}"; shift 2 ;;
    --tags) TAGS="${2:-}"; shift 2 ;;
    --source-url) SOURCE_URL="${2:-}"; shift 2 ;;
    --search) QUERY="${2:-}"; shift 2 ;;
    *) shift ;;
  esac
done

ENDPOINT="${VOFFICE_URL%/}/api/agent/research"

if [[ -n "$QUERY" || ( -z "$TOPIC" && -z "$SUMMARY" ) ]]; then
  QS=$(python3 - "$QUERY" <<'PY'
import sys, urllib.parse
q = sys.argv[1]
print(f"?q={urllib.parse.quote(q)}" if q else "")
PY
)
  curl -fsS --connect-timeout 2 --max-time 5 \
    -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
    "${ENDPOINT}${QS}"
  echo
  exit 0
fi

if [[ -z "$TOPIC" || -z "$SUMMARY" ]]; then
  echo "Usage: $0 --topic <title> --summary <findings> [--agent <slug>] [--tags <csv>] [--source-url <url>] | --search <keyword>" >&2
  exit 1
fi

PAYLOAD=$(python3 - "$AGENT" "$TOPIC" "$SUMMARY" "$TAGS" "$SOURCE_URL" <<'PY'
import json, sys

agent, topic, summary, tags, source_url = sys.argv[1:6]
print(json.dumps({
    "agent": agent,
    "title": topic,
    "summary": summary,
    "tags": tags,
    "source_url": source_url,
}, ensure_ascii=False))
PY
)

curl -fsS --connect-timeout 2 --max-time 5 \
  -X POST "$ENDPOINT" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD"
echo
