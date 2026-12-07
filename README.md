# Muse Virtual Office

Virtual Office 3D Isometrik (**WebGL Three.js + HTML/CSS Overlay**) dengan backend **Laravel Rust + SQLite** yang dikompilasi menjadi *single static binary* (`x86_64-unknown-linux-musl`) untuk **Alpine Linux**, dilengkapi skill **Agent Muse** (`virtual-office-sync`).

---

## Fitur Utama

- **Diorama WebGL 3D Isometrik (`public/virtual-office.html`):**
  - 4 ruangan lengkap: **Ruang Riset** (Rina), **Ruang Business Development** (Bima — Bounty Hunter `make.fun`), **Ruang Meeting** (Manager Muse + titik kumpul rapat), dan **Ruang Operasional** (rak server & workstation teknis).
  - Animasi mengetik, berjalan antar-ruangan melewati pintu, ring seleksi cyan bercahaya, indikator status (`Working` hijau, `Idle` kuning, `Need Approval` merah), serta proyeksi balon status 3D→2D.
  - **Smart Frame Limiter** (60 FPS saat aktif, ~24 FPS saat diam, pause saat tab disembunyikan) + fallback otomatis Canvas 2.5D jika perangkat tanpa GPU/WebGL.
- **Backend Laravel Rust + SQLite (`x86_64-unknown-linux-musl`):**
  - Hemat RAM & CPU, migrasi database tertanam langsung di dalam binary, dan sinkronisasi *real-time* via **SSE** (`/api/stream`).
  - Dual-mode **Live Chat**: meneruskan pesan ke VM Muse lewat outbound bridge (`/api/muse/inbox` & `/api/muse/reply`), atau otomatis menjawab dengan persona agen yang membaca status/progres/log terbaru dari SQLite (plus dukungan opsional gateway seperti `museai-agent`).
- **Skill Agent Muse (`muse-skill/virtual-office-sync/`):**
  - `SKILL.md`, script event non-blocking `voffice-event.sh` (timeout <= 3 detik), dan daemon `voffice-bridge.py` (stdlib Python 3 murni).

---

## Quick Deploy di Server Alpine Linux (`x86_64`)

Tidak perlu menginstall Rust, Cargo, PHP, Node.js, atau database eksternal di Alpine. Cukup unduh paket dari **GitHub Releases**:

```sh
# 1. Buat direktori aplikasi
mkdir -p /opt/virtual-office/storage/app /opt/virtual-office/storage/logs
cd /opt/virtual-office

# 2. Ekstrak release tarball terbaru
tar -xzf muse-virtual-office-v0.1.0-x86_64-alpine-musl.tar.gz --strip-components=1

# 3. Siapkan konfigurasi .env
cp .env.example .env
# Generate APP_KEY (32 bytes base64) jika belum diisi:
echo "APP_KEY=base64:$(head -c 32 /dev/urandom | base64)" >> .env
```

Edit `.env` di `/opt/virtual-office/.env`:
```ini
APP_ENV=production
APP_DEBUG=false
APP_URL=https://office.domain-anda.com
VOFFICE_API_KEY="ganti-dengan-token-rahasia-anda"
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

Atur reverse proxy HTTPS menggunakan `deploy/alpine/Caddyfile.example` atau `deploy/alpine/nginx.conf.example`.

---

## Memasang Skill di Agent Muse

Salin folder `muse-skill/virtual-office-sync/` ke direktori skill Agent Muse Anda, lalu set environment:

```bash
export VOFFICE_URL="https://office.domain-anda.com"
export VOFFICE_API_KEY="ganti-dengan-token-rahasia-anda"
```

Test kirim pergerakan dari server Muse:
```bash
bash muse-skill/virtual-office-sync/scripts/voffice-event.sh \
  --agent bima --room bizdev --status working --progress 80 \
  --task "Shortlist bounty make.fun" --thought "Hunting bounty make.fun"
```

Opsional — jalankan outbound chat bridge di VM Muse agar chat dari UI langsung dijawab oleh gateway/LLM Muse:
```bash
export MUSE_LLM_URL="http://127.0.0.1:8765/api/v1/chat/completions"
export MUSE_LLM_MODEL="muse/muse_01"
python3 muse-skill/virtual-office-sync/scripts/voffice-bridge.py --interval 1.2
```

---

## Build dari Source (`musl`) & Testing

```bash
cargo test
bash deploy/alpine/build-musl.sh
```
