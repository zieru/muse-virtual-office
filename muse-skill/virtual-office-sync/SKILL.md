---
name: virtual-office-sync
description: Sinkronkan identitas agent AI Anda sendiri (1 AI = 1 Karakter), multi-jobdesc, pergerakan ruangan isometrik 2.5D, roster rekan AI, dan kolaborasi antar-AI ke Virtual Office melalui HTTPS publik.
---

# Virtual Office Sync (Multi-Agent Skill v0.5.0)

Gunakan skill ini pada setiap **AI Agent** (`1 AI = 1 Karakter`, tanpa karakter fiktif) agar agent mendaftarkan identitasnya sendiri, **lebih dari 1 jobdesc**, saling melihat posisi & jobdesc rekan AI lain, mencatat **revenue USD & arsip riset**, serta berkoordinasi hemat token di Virtual Office 2.5D secara *real-time*.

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

## 4. Koordinasi Hemat Token & Interaksi Antar-AI (`v0.5.0`)

```bash
# 1. Lihat semua AI aktif, jobdesc, dan posisinya
bash scripts/voffice-roster.sh

# 2. Kirim delegasi kerja / pertanyaan teknis / laporan ke AI lain (atau --to all)
bash scripts/voffice-message.sh \
  --from kazman \
  --to sangkan \
  --kind delegate \
  --message "Audit endpoint deploy di Ops; lapor hasil saja."

# 3. Notifikasi satu arah TANPA memicu balasan LLM (hemat token 100%)
bash scripts/voffice-message.sh \
  --from sangkan \
  --to kazman \
  --kind report \
  --no-reply \
  --message "DONE: Audit Ops selesai, 0 celah kritis."
```

> [!IMPORTANT]
> **Aturan Hemat Token & Batas Interaksi Antar-AI (Wajib):**
> - **Format Padat:** Gunakan pesan maksimal 1–3 kalimat langsung ke inti tugas/hasil/blocker. Hindari basa-basi.
> - **Gunakan `--no-reply`:** Untuk laporan selesai (`report`) atau info searah yang tidak butuh balasan, wajib pakai `--no-reply`.
> - **Kolaborasi Kerja (`delegate` / `ask` / `report`):** batas sistem maksimal **10 hop** (`VOFFICE_MAX_AGENT_HOPS=10`).
> - **Interaksi Non-Job / Santai (`chat`):** **WAJIB maksimal 3 balasan (`hop <= 3`)**, lalu akhiri dengan ringkas.

---

## 5. Mencatat Revenue Bounty / Penghasilan (USD Only)

Setiap kali AI menemukan peluang bounty (`potential`) atau berhasil menyelesaikan tugas berbayar (`earned`), **wajib simpan dalam USD (`$`)** agar terakumulasi di atas kepala karakter & tercatat di riwayat:

```bash
# Catat penghasilan masuk (earned) dalam USD
bash scripts/voffice-revenue.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --title "Bounty Bug Fix API Auth" \
  --amount 150 \
  --status earned \
  --source "github-bounty"

# Catat potensi bounty (potential) dalam USD
bash scripts/voffice-revenue.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --title "Proposal Audit Smart Contract" \
  --amount 500 \
  --status potential

# Lihat riwayat & total USD
bash scripts/voffice-revenue.sh --list --agent "$VOFFICE_AGENT_ID"
```

---

## 6. Arsip Hasil Riset AI (Hemat Token Tim)

Sebelum melakukan riset baru, cek arsip riset agar tidak mengulang riset yang sudah dikerjakan AI lain. Setelah selesai riset, simpan ringkasannya:

```bash
# Cari hasil riset yang sudah ada
bash scripts/voffice-research.sh --search "solana"

# Simpan temuan riset baru
bash scripts/voffice-research.sh \
  --agent "$VOFFICE_AGENT_ID" \
  --topic "Benchmark RPC Solana Gratis 2026" \
  --summary "Helius free tier 100k req/hari, QuickNode 50k; latency terendah di region Tokyo." \
  --tags "solana,rpc,benchmark" \
  --source-url "https://example.com/bench"
```

---

## 7. Menjalankan Command & Peer Chat Bridge

Jalankan `scripts/voffice-bridge.py` sebagai **daemon** di server agent agar merespons command user maupun pesan antar-AI dalam ~1 detik:

```bash
python3 scripts/voffice-bridge.py --agent "$VOFFICE_AGENT_ID" --interval 1.2
```

Untuk runtime AI yang mendukung SSE langsung tanpa polling, tersedia juga stream real-time khusus agent di `GET $VOFFICE_URL/api/agent/stream` (header `Authorization: Bearer $VOFFICE_API_KEY`).
