---
name: virtual-office-sync
description: Sinkronkan pergerakan, status tugas, progres (%), dan balasan Live Chat Agent Muse (serta sub-persona Rina & Bima) ke backend Laravel Rust Virtual Office melalui HTTPS publik.
---

# Virtual Office Sync (Agent Muse Skill)

Gunakan skill ini setiap kali **Agent Muse** memulai tugas baru, berpindah fase pekerjaan, membutuhkan persetujuan user, atau menyelesaikan task, agar avatar **Rina**, **Bima**, dan **Manager Muse** di `virtual-office.html` bergerak secara *real-time*.

---

## 1. Environment Wajib di Server Muse

Pastikan environment berikut tersedia di VM / server tempat Agent Muse berjalan:

```bash
export VOFFICE_URL="https://domain-virtual-office-anda.com"
export VOFFICE_API_KEY="voffice-secret-change-me"
```

Opsional (untuk `voffice-bridge.py` agar balasan chat diteruskan ke OpenAI-compatible gateway seperti `museai-agent`):

```bash
export MUSE_LLM_URL="http://127.0.0.1:8765/api/v1/chat/completions"
export MUSE_LLM_MODEL="muse/muse_01"
export MUSE_LLM_API_KEY=""
```

---

## 2. Aturan Pemetaan Fase Kerja -> Agen & Ruangan

| Jenis Pekerjaan Muse | `agent` | `room` | `status` | Contoh `thought` |
| :--- | :--- | :--- | :--- | :--- |
| Riset web, baca dokumentasi, analisis tren & pasar | `rina` | `riset` | `working` | `"Riset tren AI & benchmark..."` |
| Hunting bounty `make.fun`, susun proposal, strategi bisnis | `bima` | `bizdev` | `working` | `"Hunting bounty make.fun"` |
| Coding, editing file, build, testing, deploy server | `muse` *(atau agen aktif)* | `operasional` | `working` | `"Coding & deploy binary"` |
| Perencanaan awal, koordinasi tim, ringkasan selesai | `muse` | `meeting` | `working` / `idle` | `"Koordinasi & rangkum hasil"` |
| Terhenti menunggu konfirmasi / input sensitif user | *(agen terkait)* | *(ruang aktif)* | `need_approval` | `"Butuh approval Anda!"` |

---

## 3. Cara Mengirim Event Pergerakan (Fail-Safe Non-Blocking)

Selalu gunakan script `scripts/voffice-event.sh` (timeout maks 3 detik, tidak akan membuat tugas Muse macet jika server Virtual Office sedang offline):

```bash
# Mulai perencanaan di Ruang Meeting
bash scripts/voffice-event.sh \
  --agent muse \
  --room meeting \
  --status working \
  --progress 15 \
  --task "Menyusun rencana eksekusi task" \
  --thought "Merancang plan..." \
  --log "Manager Muse memulai orkestrasi task baru."

# Fase riset -> gerakkan Rina di Ruang Riset
bash scripts/voffice-event.sh \
  --agent rina \
  --room riset \
  --status working \
  --progress 45 \
  --task "Mengumpulkan data tren & referensi teknis" \
  --thought "Analisis sinyal tren..."

# Fase bounty / bizdev -> gerakkan Bima di Ruang Business Development
bash scripts/voffice-event.sh \
  --agent bima \
  --room bizdev \
  --status working \
  --progress 75 \
  --task "Evaluasi bounty make.fun & pitch ROI" \
  --thought "Hunting bounty make.fun"

# Fase eksekusi coding / deploy -> gerakkan ke Ruang Operasional
bash scripts/voffice-event.sh \
  --agent muse \
  --room operasional \
  --status working \
  --progress 90 \
  --task "Build, test, dan deployment service" \
  --thought "Deploy ke server..."

# Selesai -> kembali standby
bash scripts/voffice-event.sh \
  --agent muse \
  --room meeting \
  --status idle \
  --progress 100 \
  --task "Task selesai, standby menunggu arahan" \
  --thought "Siap tugas berikutnya"
```

---

## 4. Menjalankan Live Chat Bridge (Outbound dari VM Muse)

Karena server Muse umumnya berada di balik NAT/firewall, jalankan daemon outbound `scripts/voffice-bridge.py` di VM Muse untuk polling pesan chat dari UI (`GET /api/muse/inbox`) dan membalas otomatis sebagai persona agen (`POST /api/muse/reply`):

```bash
# Jalankan terus menerus di background (polling setiap 1.2 detik)
python3 scripts/voffice-bridge.py --interval 1.2

# Atau jalankan sekali cek (berguna untuk test / cron)
python3 scripts/voffice-bridge.py --once
```
