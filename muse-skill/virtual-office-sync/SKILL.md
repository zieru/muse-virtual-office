---
name: virtual-office-sync
description: Sinkronkan identitas agent AI Anda sendiri (1 AI = 1 Karakter), multi-jobdesc, pergerakan ruangan isometrik 2.5D, Live Work Feed, dan command/chat dari Virtual Office melalui HTTPS publik.
---

# Virtual Office Sync (Multi-Agent Skill v0.3.0)

Gunakan skill ini pada setiap **AI Agent** (`1 AI = 1 Karakter`, tanpa karakter fiktif) agar agent mendaftarkan identitasnya sendiri, **lebih dari 1 jobdesc**, serta progres & log pekerjaannya ke Virtual Office 2.5D secara *real-time*.

---

## 1. Environment Wajib di Setiap Server / Runtime Agent

Setiap agent cukup mengatur environment miliknya sendiri:

```bash
export VOFFICE_URL="https://voffice.example.com"
export VOFFICE_API_KEY="voffice-secret-change-me"

# Identitas unik agent (1 AI = 1 Karakter)
export VOFFICE_AGENT_ID="architect-ai"
export VOFFICE_AGENT_NAME="Architect AI"
export VOFFICE_AGENT_ROLE="Engineering Manager"
export VOFFICE_AGENT_JOBDESCS="Arsitektur Sistem,Orkestrasi Tim AI,Code Review"
export VOFFICE_IS_MANAGER="true"          # Set "true" hanya untuk 1 Manager utama, lainnya "false"
export VOFFICE_AGENT_COLOR="#f59e0b"      # Warna jas karakter hex
```

Opsional (untuk `voffice-bridge.py` jika ingin balasan command diteruskan ke OpenAI-compatible gateway):

```bash
export AGENT_LLM_URL="http://127.0.0.1:8765/api/v1/chat/completions"
export AGENT_LLM_MODEL="gpt-4o-mini"
export AGENT_LLM_API_KEY=""
```

---

## 2. Pemetaan 4 Ruangan Fleksibel

| Jenis Pekerjaan | `room` (alias diterima) | `status` | Contoh `thought` |
| :--- | :--- | :--- | :--- |
| Koordinasi, briefing, terima command utama, rangkuman | `command` *(atau `meeting`)* | `working` / `idle` | `"Menyusun arahan tim..."` |
| Riset web, baca dokumentasi, analisis data & benchmark | `riset` *(atau `research`)* | `working` | `"Analisis benchmark & data..."` |
| Perencanaan produk, strategi, proposal, ROI | `strategy` *(atau `bizdev`)* | `working` | `"Menyusun strategi eksekusi"` |
| Coding, testing, debugging, build, deploy server | `ops` *(atau `operasional`)* | `working` | `"Deploy & verifikasi service"` |
| Menunggu konfirmasi / keputusan user | *(ruang aktif)* | `need_approval` | `"Butuh konfirmasi user!"` |

---

## 3. Mengirim Event Registrasi, Multi-Jobdesc & Pergerakan

Gunakan `scripts/voffice-event.sh` (timeout maks 3 detik, non-blocking):

```bash
# 1. Manager Agent melapor di Command & Meeting Room dengan 3 jobdesc sekaligus
bash scripts/voffice-event.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --name "$VOFFICE_AGENT_NAME" \
  --jobdescs "Arsitektur Sistem,Orkestrasi Tim,Code Review" \
  --manager "$VOFFICE_IS_MANAGER" \
  --room command \
  --status working \
  --progress 20 \
  --task "Memecah command user ke tim agent" \
  --thought "Orkestrasi task..." \
  --log "Manager menerima command dan membagi tugas ke worker."

# 2. Worker Agent melapor di Ruang Riset dengan multi-jobdesc
bash scripts/voffice-event.sh \
  --agent "researcher-ai" \
  --name "Researcher AI" \
  --jobdescs "Riset Web,Benchmark Performa,Analisis Tren" \
  --manager false \
  --room riset \
  --status working \
  --progress 50 \
  --task "Mengumpulkan referensi teknis & benchmark" \
  --thought "Analisis benchmark..."
```

---

## 4. Menjalankan Command & Chat Bridge (Outbound per Agent)

Jalankan `scripts/voffice-bridge.py` di masing-masing VM/container agent untuk polling inbox agent tersebut (`GET /api/agent/inbox?agent=$VOFFICE_AGENT_ID`) dan membalas command via `POST /api/agent/reply`:

```bash
python3 scripts/voffice-bridge.py --agent "$VOFFICE_AGENT_ID"
```
