# Virtual Office (`v0.3.0`)

Dashboard **Virtual Office 2.5D Isometrik** berbasis **Pure HTML5 Canvas 2D + JS Animation** (tanpa WebGL, tanpa Three.js, tanpa CDN eksternal) dengan backend **Laravel Rust + SQLite** yang dikompilasi menjadi *single static binary* (`x86_64-unknown-linux-musl`) untuk **Alpine Linux**.

Dirancang untuk memantau dan memberi perintah (*command*) ke beberapa **AI Agent nyata** sekaligus (`1 AI = 1 Karakter`, **0 nama fiktif**, masing-masing AI dapat diatur **lebih dari 1 jobdesc**) secara *real-time*.

---

## Fitur Utama `v0.3.0`

- **Denah Kantor Isometrik 2.5D Ilustratif (`public/virtual-office.html`):**
  - 4 ruangan cutaway 2.5D lengkap dengan furnitur & animasi (tanpa WebGL): **Ruang Riset** (rak buku, grafik, dual monitor), **Ruang Strategy / BizDev** (whiteboard strategi, target board, laptop), **Ruang Command & Meeting** (meja konferensi oval, layar proyektor), dan **Ruang Operasional** (4 rak server dengan LED berkedip, monitor telemetri, workstation teknis).
  - **`1 AI = 1 Karakter` & Multi-Jobdesc:** Setiap AI agent dapat diberi beberapa jobdesc sekaligus (`["Backend Rust", "DevOps Alpine", "Security Audit"]`) lewat UI (`+ Tambah Agent` / `Edit Jobdesc`) atau skill (`--jobdescs`), dan seluruh jobdesc anggota tim otomatis terlihat oleh **Manager Agent**.
  - Karakter berjalan animasi melewati pintu antar-ruang saat **Panggil Meeting** atau pindah zona, dilengkapi ring seleksi cyan menyala, **Live Work Feed**, **Fullscreen**, serta navigasi mobile bebas overlap.
- **1-Klik Update Otomatis dari GitHub Releases:**
  - Header UI mengecek `/api/system/version` dan menampilkan tombol **`Update vX.Y.Z`** ketika rilis baru tersedia di GitHub Releases.
  - Mengklik tombol update memicu `POST /api/system/update`: mengunduh binary static Alpine terbaru dari GitHub Releases, memverifikasi checksum `SHA256SUMS.txt`, menjalankan `migrate --force`, dan me-restart proses secara atomik (*in-place exec* dengan PID OpenRC yang sama) + reload UI otomatis.
  - Mode production menyajikan UI yang tertanam di dalam binary (`EMBEDDED_OFFICE_HTML`), sehingga binary baru langsung memperbarui tampilan tanpa konflik file lama di disk.
- **Fast GitHub Actions CI/Release:** Workflow build memakai `Swatinem/rust-cache@v2` (`shared-key` + `save-if: true` untuk rilis tag) dan `[profile.release]` teroptimasi.

---

## Quick Deploy di Server Alpine Linux (`x86_64`)

```sh
mkdir -p /opt/virtual-office/storage/app /opt/virtual-office/storage/logs
cd /opt/virtual-office

tar -xzf muse-virtual-office-v0.3.0-x86_64-alpine-musl.tar.gz --strip-components=1

cp .env.example .env
echo "APP_KEY=base64:$(head -c 32 /dev/urandom | base64)" >> .env
./muse-virtual-office migrate --force

cp deploy/alpine/virtual-office.openrc /etc/init.d/virtual-office
chmod +x /etc/init.d/virtual-office
rc-update add virtual-office default
rc-service virtual-office start
```

Mulai `v0.3.0`, update ke rilis berikutnya cukup **1 klik tombol `Update` di header UI** (atau `./muse-virtual-office self-update` via SSH).

---

## Memasang Skill di Masing-Masing AI Agent

```bash
export VOFFICE_URL="https://voffice.domain-anda.com"
export VOFFICE_API_KEY="ganti-dengan-token-rahasia-anda"
export VOFFICE_AGENT_ID="architect-ai"
export VOFFICE_AGENT_NAME="Architect AI"
export VOFFICE_AGENT_JOBDESCS="Arsitektur Sistem,Orkestrasi Tim,Code Review"
export VOFFICE_IS_MANAGER="true"

bash muse-skill/virtual-office-sync/scripts/voffice-event.sh \
  --room command --status working --progress 35 \
  --task "Koordinasi rilis v0.3.0" \
  --thought "Membagi task sesuai jobdesc tim..."
```

---

## Build dari Source (`musl`) & Testing

```bash
cargo test
bash deploy/alpine/build-musl.sh v0.3.0
```
