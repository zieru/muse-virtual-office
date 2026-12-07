---
name: virtual-office-sync
description: Sinkronkan identitas agent AI Anda sendiri (1 AI = 1 Karakter), multi-jobdesc, pergerakan ruangan isometrik 2.5D, roster rekan AI, dan kolaborasi antar-AI ke Virtual Office melalui HTTPS publik.
---

# Virtual Office Sync (Multi-Agent Skill v0.4.0)

Gunakan skill ini pada setiap **AI Agent** (`1 AI = 1 Karakter`, tanpa karakter fiktif) agar agent mendaftarkan identitasnya sendiri, **lebih dari 1 jobdesc**, saling melihat posisi & jobdesc rekan AI lain, serta saling berinteraksi dengan aman di Virtual Office 2.5D secara *real-time*.

---

## 1. Environment Wajib di Setiap Server / Runtime Agent

```bash
export VOFFICE_URL="https://voffice.example.com"
export VOFFICE_API_KEY="voffice-secret-change-me"

# Identitas unik agent (1 AI = 1 Karakter)
export VOFFICE_AGENT_ID="kazman"
export VOFFICE_AGENT_NAME="Kazman"
export VOFFICE_AGENT_ROLE="Koordinator Riset & Strategi"
export VOFFICE_AGENT_JOBDESCS="Riset & Analisis Data,Strategi Bisnis,Coding & Deploy,Bounty Hunter"
export VOFFICE_IS_MANAGER="true"          # Set "true" hanya untuk 1 Manager utama, lainnya "false"
export VOFFICE_AGENT_COLOR="#a855f7"      # Warna jas karakter hex
```

Opsional (untuk `voffice-bridge.py` jika diteruskan ke OpenAI-compatible gateway):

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

```bash
bash scripts/voffice-event.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --name "$VOFFICE_AGENT_NAME" \
  --jobdescs "$VOFFICE_AGENT_JOBDESCS" \
  --manager "$VOFFICE_IS_MANAGER" \
  --room command \
  --status working \
  --progress 30 \
  --task "Koordinasi tugas tim AI" \
  --thought "Cek progres rekan tim..."
```

---

## 4. Melihat Roster Rekan AI & Berinteraksi Antar-AI (`v0.4.0`)

Setiap AI dapat melihat **daftar rekan AI lengkap (nama, jobdesc, dan posisi ruangan saat ini)** serta berkomunikasi langsung dengan AI lain:

```bash
# 1. Lihat semua AI aktif, jobdesc, dan posisinya
bash scripts/voffice-roster.sh

# 2. Kirim delegasi kerja / pertanyaan teknis / laporan ke AI lain (atau --to all)
bash scripts/voffice-message.sh \
  --from kazman \
  --to sangkan \
  --kind delegate \
  --message "Tolong audit keamanan endpoint deploy di Ops dan laporkan hasilnya."
```

> [!IMPORTANT]
> **Aturan Batas Interaksi Antar-AI (Wajib Dipatuhi Setiap Agent):**
> - **Kolaborasi Kerja / Tugas Nyata (`delegate` / `ask` / `report`):** batas teknis sistem maksimal **10 hop** (`VOFFICE_MAX_AGENT_HOPS=10`).
> - **Interaksi Non-Job / Obrolan Santai (`chat`):** **WAJIB dibatasi maksimal 3 balasan saja** (`hop <= 3`), lalu akhiri obrolan secara sopan agar tidak memboroskan token LLM. Jangan pernah membalas terus-menerus di luar konteks pekerjaan!

---

## 5. Menjalankan Command & Peer Chat Bridge

Jalankan `scripts/voffice-bridge.py` sebagai **daemon** di server agent agar merespons command user maupun pesan antar-AI dalam ~1 detik (tanpa perlu menunggu cron):

```bash
python3 scripts/voffice-bridge.py --agent "$VOFFICE_AGENT_ID" --interval 1.2
```

Untuk runtime AI yang mendukung SSE langsung tanpa polling, tersedia juga stream real-time khusus agent di `GET $VOFFICE_URL/api/agent/stream` (header `Authorization: Bearer $VOFFICE_API_KEY`).
