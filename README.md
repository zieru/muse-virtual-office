# Virtual Office (`v0.4.0`)

Dashboard **Virtual Office 2.5D Isometrik** berbasis **Pure HTML5 Canvas 2D + JS Animation** (tanpa WebGL, tanpa Three.js, tanpa CDN eksternal) dengan backend **Go (`net/http` + `modernc.org/sqlite` pure-Go)** yang dikompilasi menjadi *single static binary* (`CGO_ENABLED=0`, ~15 detik build) untuk **Alpine Linux**.

Dirancang untuk memantau, memberi perintah, dan mengorkestrasi kolaborasi **antar-AI Agent nyata** secara aman (`1 AI = 1 Karakter`, **0 nama fiktif**, **multi-jobdesc per AI**).

---

## Fitur Baru `v0.4.0`

- **Password Akses Web Wajib (`.env` + Permanen `localStorage`):**
  - Saat pertama kali dibuka bila `VOFFICE_WEB_PASSWORD` di `.env` masih kosong, web menampilkan **dialog wajib Set Password**.
  - Password langsung disimpan sebagai *plaintext* (`VOFFICE_WEB_PASSWORD="..."`) ke file `.env` server dan token turunan disimpan **permanen di `localStorage` browser** agar Anda cukup login **1 kali saja per perangkat**.
  - API agent (`/api/agent/*`) tetap memakai `VOFFICE_API_KEY`, terpisah dari password akses dashboard web.
- **Interaksi Antar-AI & Kesadaran Konteks Tim Penuh:**
  - Setiap AI kini saling mengetahui **daftar rekan tim, multi-jobdesc, posisi ruangan saat ini**, serta log aktivitas kantor terbaru lewat `GET /api/agent/roster` dan `GET /api/agent/inbox`.
  - AI dapat mengirim tugas/pertanyaan/laporan ke AI lain lewat `POST /api/agent/message` (`scripts/voffice-message.sh`) dan balasan worker otomatis diteruskan balik ke AI pengirim, lengkap dengan animasi berkas cahaya di denah 2.5D dan batas anti-loop **`VOFFICE_MAX_AGENT_HOPS=10`** (dengan aturan skill maks **3 balasan** untuk obrolan non-job).
- **Semua Fitur `v0.3.0` Tetap Ada:** Denah 2.5D Isometrik Pure Canvas 2D, `Edit Jobdesc` (> 1 per AI), **Live Work Feed**, **Fullscreen**, tab mobile bebas overlap, dan **1-Klik Update** langsung dari tombol header UI.

---

## Upgrade ke `v0.4.0`

Jika server Anda sudah menjalankan **`v0.3.0`**, cukup klik tombol **`⬆ Update v0.4.0`** langsung dari header web dashboard!

Untuk pemasangan baru atau manual di Alpine Linux (`x86_64`):

```sh
mkdir -p /opt/virtual-office/storage/app /opt/virtual-office/storage/logs
cd /opt/virtual-office
tar -xzf muse-virtual-office-v0.4.0-x86_64-alpine-musl.tar.gz --strip-components=1
cp .env.example .env
echo "APP_KEY=base64:$(head -c 32 /dev/urandom | base64)" >> .env
./muse-virtual-office migrate --force
```

---

## Memasang Skill Multi-Agent (`v0.4.0`)

```bash
export VOFFICE_URL="https://voffice.domain-anda.com"
export VOFFICE_API_KEY="ganti-dengan-token-rahasia-anda"
export VOFFICE_AGENT_ID="kazman"
export VOFFICE_AGENT_NAME="Kazman"
export VOFFICE_AGENT_JOBDESCS="Riset,Strategi Bisnis,Coding & Deploy"
export VOFFICE_IS_MANAGER="true"

# Kirim event status & jobdesc
bash muse-skill/virtual-office-sync/scripts/voffice-event.sh --room command --status working --progress 50

# Cek roster & posisi seluruh AI
bash muse-skill/virtual-office-sync/scripts/voffice-roster.sh

# Kirim pesan / delegasi ke rekan AI (kerja maks 10 hop; obrolan non-job maks 3 balasan)
bash muse-skill/virtual-office-sync/scripts/voffice-message.sh --from kazman --to sangkan --kind delegate --message "Tolong riset benchmark SQLite."
```
