# Virtual Office (`v0.2.0`)

Dashboard **Virtual Office 2D Interaktif** berbasis **HTML/CSS/SVG + JavaScript Animation** (tanpa WebGL, tanpa CDN eksternal) dengan backend **Laravel Rust + SQLite** yang dikompilasi menjadi *single static binary* (`x86_64-unknown-linux-musl`) untuk **Alpine Linux**.

Dirancang untuk memantau dan memberi perintah (*command*) ke beberapa **AI Agent heterogen** sekaligus (misalnya **1 Manager Agent** + **3 Worker Agent**) secara *real-time*.

---

## Fitur Utama `v0.2.0`

- **Denah Kantor 2D Animasi (`public/virtual-office.html`):**
  - **Tanpa nama fiktif & tanpa branding statis:** Agen terdaftar secara dinamis lewat API/skill atau tombol **`+ Tambah Agent`** di UI, membawa nama, role, warna avatar, dan badge **`MANAGER`** masing-masing.
  - **4 Ruangan Fleksibel:** `command` (**Command & Meeting**), `riset` (**Research & Analysis**), `strategy` (**Strategy & Business**), dan `ops` (**Engineering & Ops**) — menerima alias seperti `meeting`, `research`, `bizdev`, dan `operasional`.
  - **Live Work Feed + Command & Chat Panel:** Lihat langsung apa yang sedang dikerjakan tiap agen (*progress bar*, *thought bubble*, dan log aktivitas *real-time* via SSE `/api/stream`), serta kirim command ke Manager atau worker tertentu.
  - **Fullscreen & Mobile-First:** Tombol **Fullscreen** (native + fallback iOS/Safari) dan navigasi tab bawah khusus mobile (`Denah`, `Live Feed`, `Command`).
- **Auto-Update dari GitHub Releases:**
  - Endpoint `/api/system/version` menampilkan badge pembaruan di header UI jika rilis baru tersedia di GitHub.
  - CLI bawaan `./muse-virtual-office self-update` dan script cron `deploy/alpine/auto-update.sh` untuk server Alpine Linux.
- **Skill Multi-Agent (`muse-skill/virtual-office-sync/`):**
  - `SKILL.md`, `voffice-event.sh` (kirim `VOFFICE_AGENT_ID`, `VOFFICE_AGENT_NAME`, `VOFFICE_AGENT_ROLE`, `VOFFICE_IS_MANAGER`), dan `voffice-bridge.py` (`--agent <id>` untuk polling inbox masing-masing agen).

---

## Quick Deploy di Server Alpine Linux (`x86_64`)

Tidak perlu menginstall Rust, Cargo, PHP, Node.js, atau database eksternal di Alpine. Cukup unduh paket dari **GitHub Releases**:

```sh
# 1. Buat direktori aplikasi
mkdir -p /opt/virtual-office/storage/app /opt/virtual-office/storage/logs
cd /opt/virtual-office

# 2. Ekstrak release tarball terbaru
tar -xzf muse-virtual-office-v0.2.0-x86_64-alpine-musl.tar.gz --strip-components=1

# 3. Siapkan konfigurasi .env
cp .env.example .env
echo "APP_KEY=base64:$(head -c 32 /dev/urandom | base64)" >> .env
```

Edit `.env` di `/opt/virtual-office/.env`:
```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://voffice.domain-anda.com
VOFFICE_API_KEY="ganti-dengan-token-rahasia-anda"
VOFFICE_GITHUB_REPO="zieru/muse-virtual-office"
```

Lalu jalankan migrasi database & pasang service **OpenRC**:

```sh
# 4. Migrasi SQLite (tertanam di binary)
./muse-virtual-office migrate --force

# 5. Pasang service OpenRC
cp deploy/alpine/virtual-office.openrc /etc/init.d/virtual-office
chmod +x /etc/init.d/virtual-office
rc-update add virtual-office default
rc-service virtual-office start
```

### Auto-Update di Alpine Linux

```sh
# Update manual langsung dari binary:
./muse-virtual-office self-update --yes

# Atau pasang di cron (misal tiap 1 jam) dengan deploy/alpine/auto-update.sh:
cp deploy/alpine/auto-update.sh /usr/local/bin/voffice-auto-update
chmod +x /usr/local/bin/voffice-auto-update
```

---

## Memasang Skill di Masing-Masing AI Agent

Salin folder `muse-skill/virtual-office-sync/` ke setiap runtime/server AI agent Anda, lalu set environment sesuai identitas agent tersebut:

```bash
export VOFFICE_URL="https://voffice.domain-anda.com"
export VOFFICE_API_KEY="ganti-dengan-token-rahasia-anda"
export VOFFICE_AGENT_ID="architect-ai"
export VOFFICE_AGENT_NAME="Architect AI"
export VOFFICE_AGENT_ROLE="Engineering Manager"
export VOFFICE_IS_MANAGER="true"
```

Test kirim registrasi & pergerakan dari agent:
```bash
bash muse-skill/virtual-office-sync/scripts/voffice-event.sh \
  --room command --status working --progress 35 \
  --task "Koordinasi arsitektur v0.2.0" \
  --thought "Membagi task ke worker..." \
  --log "Manager aktif di Command Room."
```

Jalankan outbound command/chat bridge per agent:
```bash
python3 muse-skill/virtual-office-sync/scripts/voffice-bridge.py --agent "$VOFFICE_AGENT_ID" --interval 1.2
```

---

## Build dari Source (`musl`) & Testing

```bash
cargo test
bash deploy/alpine/build-musl.sh v0.2.0
```
