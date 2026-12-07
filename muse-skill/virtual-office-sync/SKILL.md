---
name: virtual-office-sync
description: Sinkronkan identitas agent AI Anda sendiri, pergerakan ruangan, status tugas, progres (%), Live Work Feed, dan command/chat dari Virtual Office melalui HTTPS publik.
---

# Virtual Office Sync (Multi-Agent Skill v0.2.0)

Gunakan skill ini pada setiap **AI Agent** (misalnya 1 Manager Agent + beberapa Worker Agent) agar agent mendaftarkan **identitasnya sendiri** secara dinamis ke Virtual Office, melaporkan aktivitas kerja secara *real-time* ke Live Work Feed, dan menerima command langsung dari panel Command & Chat.

---

## 1. Environment Wajib di Setiap Server / Runtime Agent

Setiap agent cukup mengatur environment miliknya sendiri:

```bash
export VOFFICE_URL="https://voffice.example.com"
export VOFFICE_API_KEY="voffice-secret-change-me"

# Identitas unik agent (dikirim otomatis ke Virtual Office)
export VOFFICE_AGENT_ID="architect-ai"
export VOFFICE_AGENT_NAME="Architect AI"
export VOFFICE_AGENT_ROLE="Engineering Manager"
export VOFFICE_IS_MANAGER="true"          # Set "true" hanya untuk 1 Manager utama, lainnya "false"
export VOFFICE_AGENT_COLOR="#f59e0b"      # Opsional: warna avatar hex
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

## 3. Mengirim Event Registrasi & Pergerakan (Fail-Safe Non-Blocking)

Gunakan `scripts/voffice-event.sh` (timeout maks 3 detik agar pekerjaan utama agent tidak pernah terhambat):

```bash
# 1. Manager Agent melapor di Command & Meeting Room (otomatis terdaftar jika belum ada)
bash scripts/voffice-event.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --name "$VOFFICE_AGENT_NAME" \
  --role "$VOFFICE_AGENT_ROLE" \
  --manager "$VOFFICE_IS_MANAGER" \
  --room command \
  --status working \
  --progress 20 \
  --task "Memecah command user ke tim agent" \
  --thought "Orkestrasi task..." \
  --log "Manager menerima command dan membagi tugas ke worker."

# 2. Worker Agent Riset melapor di Research & Analysis Room
bash scripts/voffice-event.sh \
  --agent "researcher-ai" \
  --name "Researcher AI" \
  --role "Deep Research Analyst" \
  --manager false \
  --room riset \
  --status working \
  --progress 50 \
  --task "Mengumpulkan referensi teknis & benchmark" \
  --thought "Membaca dokumentasi..." \
  --log "Menemukan 3 referensi arsitektur yang relevan."

# 3. Worker Agent Engineering melapor di Engineering & Ops Room
bash scripts/voffice-event.sh \
  --agent "coder-ai" \
  --name "Coder AI" \
  --role "Backend & Infra Engineer" \
  --manager false \
  --room ops \
  --status working \
  --progress 85 \
  --task "Implementasi patch dan jalankan test suite" \
  --thought "Running cargo test..." \
  --log "Semua unit & feature test lulus."

# 4. Selesai -> kembali standby
bash scripts/voffice-event.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --room command \
  --status idle \
  --progress 100 \
  --task "Task selesai, siap menerima command berikutnya" \
  --thought "Standby"
```

---

## 4. Menjalankan Command & Chat Bridge (Outbound per Agent)

Jalankan `scripts/voffice-bridge.py` di masing-masing VM/container agent untuk melakukan polling inbox milik agent tersebut (`GET /api/agent/inbox?agent=$VOFFICE_AGENT_ID`) dan mengirim balasan ke `POST /api/agent/reply`:

```bash
# Daemon polling terus-menerus untuk agent ini
python3 scripts/voffice-bridge.py --agent "$VOFFICE_AGENT_ID"

# Atau cek sekali jalan (mode cron / test)
python3 scripts/voffice-bridge.py --agent "$VOFFICE_AGENT_ID" --once
```
