#!/usr/bin/env bash
# Inspect all registered AI teammates, jobdescs, room positions, and online status
set -euo pipefail

VOFFICE_URL="${VOFFICE_URL:-http://127.0.0.1:8080}"
VOFFICE_API_KEY="${VOFFICE_API_KEY:-voffice-secret-change-me}"

ENDPOINT="${VOFFICE_URL%/}/api/agent/roster"
RAW_JSON="$(curl -fsS --connect-timeout 2 --max-time 5 \
  -H "Authorization: Bearer ${VOFFICE_API_KEY}" \
  "$ENDPOINT")"

python3 - "$RAW_JSON" <<'PY'
import json, sys

data = json.loads(sys.argv[1])
for a in data.get("agents", []):
    mgr = " [MANAGER]" if a.get("is_manager") else ""
    online = "ONLINE" if a.get("online") else "idle-poll"
    jobs = ", ".join(a.get("jobdescs") or [])
    name = a.get("name", "")
    slug = a.get("slug", "")
    room = a.get("room_label", "")
    status = a.get("status", "")
    progress = a.get("progress", 0)
    task = a.get("current_task", "")
    print(f"- {name} ({slug}){mgr} @ {room} [{status} {progress}%, {online}]")
    print(f"  Jobdesc: {jobs}")
    print(f"  Task: {task}")
PY
