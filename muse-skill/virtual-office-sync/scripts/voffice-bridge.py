#!/usr/bin/env python3
"""
Outbound Live Chat Bridge for Agent Muse -> Muse Virtual Office (Laravel Rust).
Zero third-party dependencies (Python 3 stdlib only).

Polls GET $VOFFICE_URL/api/muse/inbox, generates persona reply via MUSE_LLM_URL
(e.g. museai-agent OpenAI-compatible gateway) or smart persona fallback, and
posts back to POST $VOFFICE_URL/api/muse/reply.
"""

import argparse
import json
import os
import sys
import time
import urllib.error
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


def call_muse_llm(item: dict) -> str | None:
    llm_url = env_str("MUSE_LLM_URL")
    if not llm_url:
        return None

    model = env_str("MUSE_LLM_MODEL", "muse/muse_01")
    llm_key = env_str("MUSE_LLM_API_KEY")
    logs = item.get("recent_logs") or []
    logs_text = "\n".join(f"- {l.get('message', '')}" for l in logs[:5]) or "- Belum ada log baru."

    system_prompt = (
        f"{item.get('system_prompt', '')}\n\n"
        f"Log aktivitas terbaru:\n{logs_text}\n\n"
        "Jawablah singkat, strategis, natural dalam bahasa Indonesia (maksimal 3-4 kalimat)."
    )

    headers = {}
    if llm_key:
        headers["Authorization"] = f"Bearer {llm_key}"

    payload = {
        "model": model,
        "messages": [
            {"role": "system", "content": system_prompt},
            {"role": "user", "content": item.get("user_message", "")},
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


def persona_fallback(item: dict) -> str:
    agent = item.get("agent", "muse")
    room = item.get("current_room", "meeting")
    task = item.get("current_task", "")
    progress = item.get("progress", 0)
    status = item.get("status", "working")
    user_msg = item.get("user_message", "").strip()
    logs = item.get("recent_logs") or []
    last_log = logs[0].get("message", "") if logs else ""

    if agent == "bima":
        return (
            f"[Muse VM • Bima] Siap Bos! Dari ruang {room}, progres '{task}' saat ini di {progress}% ({status}). "
            f"Menindaklanjuti pesan Anda (\"{user_msg[:70]}\"), saya prioritaskan eksekusi bounty make.fun dengan potensi ROI tertinggi. "
            + (f"Log terakhir: {last_log}" if last_log else "")
        ).strip()
    if agent == "rina":
        return (
            f"[Muse VM • Rina] Update dari ruang {room} ({progress}%): riset '{task}' berjalan aktif. "
            f"Topik \"{user_msg[:70]}\" langsung saya masukkan ke analisis tren & benchmark untuk tim."
        )
    return (
        f"[Muse VM • Manager Muse] Arahan \"{user_msg[:70]}\" diterima di ruang {room}. "
        f"Status koordinasi ({progress}%, {status}): '{task}' terus berjalan sesuai rencana."
    )


def process_once(voffice_url: str, api_key: str) -> int:
    auth_headers = {"Authorization": f"Bearer {api_key}"}
    inbox_url = f"{voffice_url.rstrip('/')}/api/muse/inbox"
    reply_url = f"{voffice_url.rstrip('/')}/api/muse/reply"

    data = http_json(inbox_url, method="GET", headers=auth_headers, timeout=5.0)
    pending = data.get("pending") or []
    handled = 0

    for item in pending:
        reply_text = call_muse_llm(item) or persona_fallback(item)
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
        print(f"[bridge] Replied to message #{item['message_id']} as {item['agent']}")

    return handled


def main() -> int:
    parser = argparse.ArgumentParser(description="Muse Virtual Office Outbound Chat Bridge")
    parser.add_argument("--once", action="store_true", help="Poll once and exit")
    parser.add_argument("--interval", type=float, default=1.2, help="Polling interval in seconds")
    args = parser.parse_args()

    voffice_url = env_str("VOFFICE_URL", "http://127.0.0.1:8080")
    api_key = env_str("VOFFICE_API_KEY", "voffice-secret-change-me")

    if args.once:
        process_once(voffice_url, api_key)
        return 0

    print(f"[bridge] Listening inbox at {voffice_url} (interval={args.interval}s)")
    while True:
        try:
            process_once(voffice_url, api_key)
        except urllib.error.HTTPError as exc:
            print(f"[bridge] HTTP error {exc.code}: {exc.reason}", file=sys.stderr)
        except Exception as exc:
            print(f"[bridge] Connection warning: {exc}", file=sys.stderr)
        time.sleep(max(0.3, args.interval))


if __name__ == "__main__":
    raise SystemExit(main())
