# Video To Frame — Dataset Builder

Dashboard untuk mengubah video jadi kumpulan gambar (frame), sebagai bahan
anotasi di **Label Studio** untuk training **YOLO**.

## Aplikasi Windows (Go) — disarankan

Backend sudah di-port ke Go: satu file `VideoToFrame.exe` (UI ikut di-embed),
memakai `ffmpeg` yang dibundel untuk membaca video. Tidak perlu Python/OpenCV.

**Install:** jalankan `dist\VideoToFrame-Setup-<versi>.exe`. Tidak butuh hak admin
(default ke `%LOCALAPPDATA%\Programs\Video To Frame`).

Saat dibuka, aplikasi menjalankan server lokal di `http://127.0.0.1:5757` lalu
membuka jendela aplikasi (Edge/Chrome mode app). Ikon di **system tray**:
buka ulang jendela, buka di browser, buka folder data, keluar.

Data project disimpan di `%LOCALAPPDATA%\VideoToFrame\projects` (tidak terhapus
saat uninstall). Format `meta.json` sama dengan versi Python, jadi project lama
bisa dipindah ke sana.

Opsi command line:

| Flag           | Default                    | Isi                                        |
|----------------|----------------------------|--------------------------------------------|
| `-data`        | `%LOCALAPPDATA%\VideoToFrame` | folder data (atau env `VTF_DATA_DIR`)  |
| `-port`        | `5757`                     | kalau dipakai program lain, pilih port acak |
| `-host`        | `127.0.0.1`                | `0.0.0.0` supaya bisa diakses dari LAN      |
| `-no-browser`  |                            | jangan buka jendela saat start              |
| `-no-tray`     |                            | mode server/console tanpa ikon tray         |

### Build

Butuh Go 1.24+, ffmpeg (build shared/static, default `C:fmpegin`), dan
Inno Setup 6 (`winget install JRSoftware.InnoSetup`).

```powershell
.uild.ps1 -Version 1.0.0                 # exe + installer
.uild.ps1 -FfmpegDir D:fmpegin       # ffmpeg dari lokasi lain
.uild.ps1 -SkipInstaller                 # hanya distpp (portable)
```

Development tanpa build installer:

```bash
go run ./cmd/videotoframe -data . -no-tray     # pakai folder projects/ di repo
```

Ikon dibuat oleh `go run ./tools/genicon cmd/videotoframe`.

## Versi Python (lama)

```bash
pip install -r requirements.txt
python app.py
```

Buka http://127.0.0.1:5000

## Halaman

| URL             | Isi                                                  |
|-----------------|------------------------------------------------------|
| `/`             | Daftar semua project (kartu + thumbnail)             |
| `/new`          | Import video baru                                    |
| `/project/<id>` | Review: parameter, ekstraksi, preview & edit frame   |

Tiap halaman punya URL sendiri, jadi bisa di-bookmark dan tombol back browser jalan.

## Struktur

```
cmd/videotoframe/          entrypoint Go: server lokal, tray, jendela app, ikon
internal/core/             logika inti Go
  config.go                folder data, limit
  video.go                 ffprobe, rencana frame, pembaca frame (ffmpeg pipe)
  imageops.go              resize, dHash, blur (variance of Laplacian), encode
  storage.go               meta.json, daftar/hapus project, ZIP
  extractor.go             job ekstraksi + progress (encode paralel)
web/
  server.go                endpoint halaman + API (Go), embed aset
  templates_go/            template halaman versi Go
  static/                  CSS + JS (dipakai versi Go dan Python)
  templates/, *.py         versi Python (Flask)
core/                      versi Python
installer/VideoToFrame.iss skrip Inno Setup
build.ps1                  build exe + installer
tools/genicon/             generator ikon aplikasi
```

## Tema & tampilan

- **Tema terang/gelap** — tombol di kanan atas. Awalnya mengikuti setting OS,
  pilihan manual disimpan di `localStorage` dan berlaku di semua halaman.
- **Kerapatan grid** — slider di panel Preview, 2–10 gambar per baris.
  Makin sedikit per baris = gambar makin besar (memudahkan cek detail sebelum
  anotasi). Pilihan ikut tersimpan.

## Data project

Setiap project disimpan di `<folder data>/projects/<tanggal>_<nama>/`:

```
source.mp4     video asli (disimpan agar bisa ekstrak ulang tanpa upload lagi)
frames/        hasil ekstraksi
meta.json      info video + parameter terakhir + daftar frame
download.zip   dibuat saat diunduh, otomatis dibangun ulang kalau frame berubah
```

## Parameter

- **Mode jumlah** — Jumlah Target (disebar merata), Tiap N Frame, atau FPS
- **Rentang waktu** — hanya ambil potongan tertentu dari video
- **Resolusi** — asli / 1440 / 1080 / 720 / 640 (ideal YOLO) / 480 / custom
- **Format & kualitas** — JPG / PNG / WEBP, kualitas 1–100
- **Prefix nama file** — penomoran urut, mis. `sawit_000000.jpg`
- **Buang frame kembar** — dHash, berguna untuk CCTV / video statis
- **Buang frame blur** — variance of Laplacian

## Isi ZIP

```
images/       semua frame
info.json     parameter & info video, untuk reproduksibilitas dataset
```
