#!/usr/bin/env python3
"""
Outbound Command & Peer Chat Bridge for AI Agents -> Virtual Office v0.4.0 (Laravel Rust).
Zero third-party dependencies (Python 3 stdlib only).

Polls GET $VOFFICE_URL/api/agent/inbox?agent=<id> (handles both human Commander
commands and peer AI messages), includes teammate jobdescs + room positions and
recent office activity in the LLM context, and posts replies to POST /api/agent/reply.
"""

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request


def env_str(name: str, default: str = "") -> str:
    return os.environ.get(name, default).strip()


def http_json(url: str, method: str = "GET", headers: dict | None = None, payload: dict | None = None, timeout: float = 5.0):
    body = None if payload is None else json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req_headers = {"Accept": "application/json"}
    if body is not None:
        req_headers["Content-Type"] = "application/json"
    if headers:
        req_headers.update(headers)
    req = urllib.request.Request(url, data=body, headers=req_headers, method=method)
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        raw = resp.read().decode("utf-8")
        return json.loads(raw) if raw else {}


def call_agent_llm(item: dict) -> str | None:
    llm_url = env_str("AGENT_LLM_URL") or env_str("MUSE_LLM_URL")
    if not llm_url:
        return None

    model = env_str("AGENT_LLM_MODEL") or env_str("MUSE_LLM_MODEL", "gpt-4o-mini")
    llm_key = env_str("AGENT_LLM_API_KEY") or env_str("MUSE_LLM_API_KEY")
    logs = item.get("recent_logs") or []
    logs_text = "\n".join(f"- {l.get('message', '')}" for l in logs[:3]) or "-"

    office_compact = item.get("recent_office_compact") or ""
    if not office_compact:
        office_activity = item.get("recent_office_activity") or []
        office_compact = " | ".join(l.get("message", "") for l in office_activity[:4]) or "-"

    team_compact = item.get("teammates_compact") or ""
    if not team_compact:
        teammates = item.get("teammates") or []
        team_compact = "\n".join(
            f"{t.get('slug')}[{'MGR,' if t.get('is_manager') else ''}{t.get('current_room')},{t.get('status')},{t.get('progress')}%,${t.get('total_earned_usd', 0)}]"
            for t in teammates
        ) or "-"

    sender_note = ""
    if item.get("sender") == "peer":
        sender_note = (
            f"\nPeer '{item.get('from_agent')}' (hop {item.get('hop_count', 1)}/{item.get('max_hops', 10)}). "
            "Jika non-job & hop>=3, akhiri ringkas."
        )

    system_prompt = (
        f"{item.get('system_prompt', '')}\n"
        f"Tim: {team_compact}\n"
        f"Logmu:\n{logs_text}\n"
        f"Kantor: {office_compact}"
        f"{sender_note}\n"
        "Jawab padat (1-3 kalimat, langsung aksi/hasil, bahasa Indonesia)."
    )

    headers = {}
    if llm_key:
        headers["Authorization"] = f"Bearer {llm_key}"

    payload = {
        "model": model,
        "messages": [
            {"role": "system", "content": system_prompt},
            {"role": "user", "content": f"[{item.get('sender_name', 'User')}] {item.get('user_message', '')}"},
        ],
    }

    try:
        res = http_json(llm_url, method="POST", headers=headers, payload=payload, timeout=20.0)
        choices = res.get("choices") or []
        if choices:
            content = (choices[0].get("message") or {}).get("content", "").strip()
            if content:
                return content
    except Exception as exc:
        print(f"[bridge] LLM gateway warning ({llm_url}): {exc}", file=sys.stderr)
    return None


def agent_fallback(item: dict) -> str:
    agent_name = item.get("agent_name") or item.get("agent", "agent")
    is_manager = bool(item.get("is_manager", False))
    jobs = ", ".join(item.get("jobdescs") or []) or (item.get("agent_role") or "AI Agent")
    room = item.get("room_label") or item.get("current_room", "command")
    task = item.get("current_task", "")
    progress = item.get("progress", 0)
    status = item.get("status", "working")
    user_msg = item.get("user_message", "").strip()

    prefix = f"[{agent_name} • Manager]" if is_manager else f"[{agent_name}]"
    if item.get("sender") == "peer":
        peer = item.get("from_agent") or item.get("sender_name") or "rekan AI"
        return (
            f"{prefix} Pesan dari {peer} diterima di {room} (hop {item.get('hop_count', 1)}/{item.get('max_hops', 10)}): "
            f"\"{user_msg[:75]}\". Saya selaraskan dengan jobdesc ({jobs}) dan tugas aktif '{task}' ({progress}%)."
        )

    logs = item.get("recent_logs") or []
    last_log = logs[0].get("message", "") if logs else ""
    base = (
        f"{prefix} Command \"{user_msg[:80]}\" diterima di {room}. "
        f"Status: {status} ({progress}%), jobdesc: [{jobs}], fokus: '{task}'."
    )
    if last_log:
        base += f" Log terakhir: {last_log}"
    return base


def process_once(voffice_url: str, api_key: str, agent_id: str = "") -> int:
    auth_headers = {"Authorization": f"Bearer {api_key}"}
    base = voffice_url.rstrip("/")
    query = f"?agent={urllib.parse.quote(agent_id)}" if agent_id else ""
    inbox_url = f"{base}/api/agent/inbox{query}"
    reply_url = f"{base}/api/agent/reply"

    data = http_json(inbox_url, method="GET", headers=auth_headers, timeout=5.0)
    pending = data.get("pending") or []
    handled = 0

    for item in pending:
        if item.get("no_reply"):
            print(f"[bridge] Skipped reply for one-way message #{item['message_id']} ({item.get('sender')}) to {item['agent']}")
            continue
        reply_text = call_agent_llm(item) or agent_fallback(item)
        http_json(
            reply_url,
            method="POST",
            headers=auth_headers,
            payload={
                "agent": item["agent"],
                "in_reply_to": item["message_id"],
                "message": reply_text,
            },
            timeout=5.0,
        )
        handled += 1
        print(f"[bridge] Replied to message #{item['message_id']} ({item.get('sender')}) as {item['agent']}")

    return handled


def main() -> int:
    parser = argparse.ArgumentParser(description="Virtual Office Outbound Command & Peer Chat Bridge")
    parser.add_argument("--agent", default=env_str("VOFFICE_AGENT_ID"), help="Filter inbox for this agent slug")
    parser.add_argument("--once", action="store_true", help="Poll once and exit")
    parser.add_argument("--interval", type=float, default=1.2, help="Polling interval in seconds")
    args = parser.parse_args()

    voffice_url = env_str("VOFFICE_URL", "http://127.0.0.1:8080")
    api_key = env_str("VOFFICE_API_KEY", "voffice-secret-change-me")

    if args.once:
        process_once(voffice_url, api_key, args.agent)
        return 0

    target = args.agent or "all agents"
    print(f"[bridge] Listening inbox at {voffice_url} for {target} (interval={args.interval}s)")
    while True:
        try:
            process_once(voffice_url, api_key, args.agent)
        except urllib.error.HTTPError as exc:
            print(f"[bridge] HTTP error {exc.code}: {exc.reason}", file=sys.stderr)
        except Exception as exc:
            print(f"[bridge] Connection warning: {exc}", file=sys.stderr)
        time.sleep(max(0.3, args.interval))


if __name__ == "__main__":
    raise SystemExit(main())
