#!/usr/bin/env bash
# Fail-safe non-blocking event emitter for Agent Muse -> Muse Virtual Office
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

AGENT="muse"
ROOM=""
STATUS="working"
PROGRESS=""
TASK=""
THOUGHT=""
LOG_MSG=""
EVENT_TYPE="muse_event"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --agent) AGENT="${2:-muse}"; shift 2 ;;
    --room) ROOM="${2:-}"; shift 2 ;;
    --status) STATUS="${2:-working}"; shift 2 ;;
    --progress) PROGRESS="${2:-}"; shift 2 ;;
    --task) TASK="${2:-}"; shift 2 ;;
    --thought) THOUGHT="${2:-}"; shift 2 ;;
    --log) LOG_MSG="${2:-}"; shift 2 ;;
    --event) EVENT_TYPE="${2:-muse_event}"; shift 2 ;;
    *) shift ;;
  esac
done

PAYLOAD=$(python3 - "$AGENT" "$ROOM" "$STATUS" "$PROGRESS" "$TASK" "$THOUGHT" "$LOG_MSG" "$EVENT_TYPE" <<'PY'
import json, sys

agent, room, status, progress, task, thought, log_msg, event_type = sys.argv[1:9]
data = {"agent": agent}
if room:
    data["room"] = room
if status:
    data["status"] = status
if progress != "":
    try:
        data["progress"] = max(0, min(100, int(progress)))
    except ValueError:
        pass
if task:
    data["task"] = task
if thought:
    data["thought"] = thought
if log_msg:
    data["log"] = log_msg
if event_type:
    data["event_type"] = event_type
print(json.dumps(data, ensure_ascii=False))
PY
)

ENDPOINT="${VOFFICE_URL%/}/api/muse/event"

# Timeout strictly bounded so Muse's primary task never stalls if Virtual Office is offline.
curl -fsS --connect-timeout 2 --max-time 3 \
  -X POST "$ENDPOINT" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD" >/dev/null 2>&1 || true
