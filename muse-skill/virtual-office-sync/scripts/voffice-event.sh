#!/usr/bin/env bash
# Fail-safe non-blocking event emitter for AI Agents -> Virtual Office v0.3.0
set -u

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

AGENT="${VOFFICE_AGENT_ID:-agent-1}"
NAME="${VOFFICE_AGENT_NAME:-}"
ROLE="${VOFFICE_AGENT_ROLE:-}"
JOBDESCS="${VOFFICE_AGENT_JOBDESCS:-}"
IS_MANAGER="${VOFFICE_IS_MANAGER:-}"
COLOR="${VOFFICE_AGENT_COLOR:-}"
ROOM=""
STATUS="working"
PROGRESS=""
TASK=""
THOUGHT=""
LOG_MSG=""
EVENT_TYPE="agent_event"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --agent) AGENT="${2:-$AGENT}"; shift 2 ;;
    --name) NAME="${2:-}"; shift 2 ;;
    --role) ROLE="${2:-}"; shift 2 ;;
    --jobdescs) JOBDESCS="${2:-}"; shift 2 ;;
    --manager) IS_MANAGER="${2:-true}"; shift 2 ;;
    --color) COLOR="${2:-}"; shift 2 ;;
    --room) ROOM="${2:-}"; shift 2 ;;
    --status) STATUS="${2:-working}"; shift 2 ;;
    --progress) PROGRESS="${2:-}"; shift 2 ;;
    --task) TASK="${2:-}"; shift 2 ;;
    --thought) THOUGHT="${2:-}"; shift 2 ;;
    --log) LOG_MSG="${2:-}"; shift 2 ;;
    --event) EVENT_TYPE="${2:-agent_event}"; shift 2 ;;
    *) shift ;;
  esac
done

PAYLOAD=$(python3 - "$AGENT" "$NAME" "$ROLE" "$JOBDESCS" "$IS_MANAGER" "$COLOR" "$ROOM" "$STATUS" "$PROGRESS" "$TASK" "$THOUGHT" "$LOG_MSG" "$EVENT_TYPE" <<'PY'
import json, sys

agent, name, role, jobdescs, is_mgr, color, room, status, progress, task, thought, log_msg, event_type = sys.argv[1:14]
data = {"agent": agent}
if name:
    data["name"] = name
if role:
    data["role"] = role
if jobdescs:
    items = [j.strip() for j in jobdescs.split(",") if j.strip()]
    if items:
        data["jobdescs"] = items
if is_mgr != "":
    low = is_mgr.strip().lower()
    if low in ("true", "1", "yes", "ya"):
        data["is_manager"] = True
    elif low in ("false", "0", "no", "tidak"):
        data["is_manager"] = False
if color:
    data["avatar_color"] = color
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

ENDPOINT="${VOFFICE_URL%/}/api/agent/event"

# Timeout strictly bounded so primary agent task never stalls if Virtual Office is offline.
curl -fsS --connect-timeout 2 --max-time 3 \
  -X POST "$ENDPOINT" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  -d "$PAYLOAD" >/dev/null 2>&1 || true
