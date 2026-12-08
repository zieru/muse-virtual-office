#!/usr/bin/env bash
# Non-blocking inter-agent message & delegation sender for Virtual Office v0.4.0
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

FROM_AGENT="${VOFFICE_AGENT_ID:-agent-1}"
TO_AGENT=""
KIND="chat"
MESSAGE=""
IN_REPLY_TO=""
NO_REPLY="false"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --from) FROM_AGENT="${2:-$FROM_AGENT}"; shift 2 ;;
    --to) TO_AGENT="${2:-}"; shift 2 ;;
    --kind) KIND="${2:-chat}"; shift 2 ;;
    --message) MESSAGE="${2:-}"; shift 2 ;;
    --reply-to) IN_REPLY_TO="${2:-}"; shift 2 ;;
    --no-reply) NO_REPLY="true"; shift ;;
    *) shift ;;
  esac
done

if [[ -z "$TO_AGENT" || -z "$MESSAGE" ]]; then
  echo "Usage: $0 --to <agent-slug|all> --message <text> [--from <slug>] [--kind delegate|ask|report|chat] [--reply-to <id>] [--no-reply]" >&2
  exit 1
fi

PAYLOAD=$(python3 - "$FROM_AGENT" "$TO_AGENT" "$KIND" "$MESSAGE" "$IN_REPLY_TO" "$NO_REPLY" <<'PY'
import json, sys

from_agent, to_agent, kind, message, reply_to, no_reply = sys.argv[1:7]
data = {
    "from_agent": from_agent,
    "to_agent": to_agent,
    "kind": kind,
    "message": message,
    "no_reply": no_reply == "true",
}
if reply_to:
    try:
        data["in_reply_to"] = int(reply_to)
    except ValueError:
        pass
print(json.dumps(data, ensure_ascii=False))
PY
)

ENDPOINT="${VOFFICE_URL%/}/api/agent/message"
curl -fsS --connect-timeout 2 --max-time 5 \
  -X POST "$ENDPOINT" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD"
echo
