# Video To Frame — Dataset Builder

Dashboard untuk mengubah video jadi kumpulan gambar (frame), sebagai bahan
anotasi di **Label Studio** untuk training **YOLO**.

## Menjalankan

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
app.py                     entrypoint — jalankan ini
core/
  config.py                konfigurasi (path, limit, port)
  utils.py                 helper: slug, ukuran, path project
  video.py                 operasi OpenCV: probe, resize, dedup, blur, rencana frame
  storage.py               baca/tulis project di disk, daftar, hapus, ZIP
  extractor.py             worker ekstraksi (thread) + progress
web/
  __init__.py              Flask app factory
  routes.py                endpoint halaman + API
  templates/
    base.html              kerangka: header, nav, tema, modal
    projects.html          halaman daftar project
    new.html               halaman import
    review.html            halaman review
  static/css/style.css     tampilan + token tema terang/gelap
  static/js/
    common.js              tema, toast, helper API, modal (dipakai semua halaman)
    projects.js            logika halaman daftar
    new.js                 logika upload
    review.js              parameter, ekstraksi, grid, seleksi frame
projects/                  data tersimpan (dibuat otomatis, tidak di-commit)
```

## Tema & tampilan

- **Tema terang/gelap** — tombol di kanan atas. Awalnya mengikuti setting OS,
  pilihan manual disimpan di `localStorage` dan berlaku di semua halaman.
- **Kerapatan grid** — slider di panel Preview, 2–10 gambar per baris.
  Makin sedikit per baris = gambar makin besar (memudahkan cek detail sebelum
  anotasi). Pilihan ikut tersimpan.

## Data project

Setiap project disimpan di `projects/<tanggal>_<nama>/`:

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
