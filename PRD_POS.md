# PRD — Sistem Kasir (POS) MVP

## 1. Tujuan & Pengguna
- **Tujuan**: Membangun aplikasi Point of Sale (POS) ringan, cepat, dan akurat untuk operasional kasir harian menggunakan arsitektur Go bergaya Laravel (`laravel/go` v0.5.0) dan antarmuka Inertia + React + TypeScript + Vite.
- **Pengguna**:
  - **Kasir**: mencari/scan produk, mengelola keranjang, memberikan diskon opsional, menerima pembayaran, menyelesaikan checkout atomik, dan mencetak struk thermal.
  - **Admin / Pengelola Toko**: mengelola master kategori & produk (harga, stok, SKU/barcode, status aktif) serta meninjau riwayat transaksi.

## 2. Arsitektur & Stack Teknis
- **Backend**: Go (`models/`, `services/`, `handlers/`, `routes/`, `database/`), mengikuti konvensi direktori `laravel/go` v0.5.0.
- **Database**:
  - **Pengembangan & pengujian lokal**: **SQLite** (tanpa perlu server database terpisah).
  - **Deploy produksi**: **PostgreSQL** (migrasi & `CheckoutServiceOptions` dijaga database-agnostic).
- **Frontend**: Inertia + React + TypeScript + Vite (ditempatkan pada `resources/`).
- **Format Uang**: Seluruh nominal disimpan dan dihitung di server sebagai integer `int64` (Rupiah bulat, tanpa desimal/floating-point). Pemformatan `"Rp 10.000"` hanya dilakukan pada layer presentasi / struk.

## 3. Cakupan MVP
1. **CRUD Kategori** (`categories`): tambah, ubah, daftar, filter status aktif, hapus (dibatasi `ON DELETE RESTRICT` bila masih digunakan produk).
2. **CRUD Produk** (`products`): tambah, ubah, daftar, status aktif, relasi ke kategori, SKU unik, barcode opsional unik, harga & stok non-negatif.
3. **Pencarian & Scan Barcode**: input teks keyboard standar (mendukung barcode scanner USB HID yang mengirim karakter + Enter).
4. **Keranjang Belanja & Diskon Opsional**: tambah/kurang/hapus item, penggabungan item dengan `product_id` duplikat, diskon nominal (`discount`) **atau** persentase (`discount_percent`).
5. **Pembayaran & Kalkulasi Kembalian**: metode pembayaran (`cash`, `qris`, `transfer`, `card`), validasi `paid_amount >= total`, hitung `change_amount`.
6. **Checkout Atomik**: validasi item & stok, hitung ulang harga/subtotal/diskon/total di server, kurangi stok secara bersyarat (`WHERE stock >= qty`), simpan `transactions` + `transaction_items` (dengan snapshot `product_name` & `unit_price`) di dalam satu transaksi database, serta proteksi double-submit menggunakan `idempotency_key`.
7. **Riwayat Transaksi**: daftar transaksi, pencarian nomor invoice, filter tanggal, dan detail item snapshot.
8. **Cetak Struk Thermal 58mm / 80mm**: tampilan cetak browser menggunakan `@media print` dengan preset lebar 58mm (~32 kolom monospace) dan 80mm (~48 kolom monospace).

## 4. Di Luar Cakupan MVP (Ditunda)
- Void / retur transaksi dan pemulihan stok otomatis.
- Perhitungan pajak / PPN kompleks.
- Cetak ESC/POS langsung ke hardware (WebUSB/WebSerial/agent lokal).
- Multi-cabang dan manajemen hak akses lanjutan di luar alur POS.

## 5. Aturan Bisnis & Keandalan Data
- Harga satuan, subtotal item, subtotal transaksi, diskon, total, dan kembalian **selalu dihitung di server** dari data tabel `products`.
- Produk nonaktif atau stok kurang wajib ditolak dengan HTTP `422` dan peta error field dot-notation yang kompatibel dengan Inertia (`items.0.qty`, `items.0.product_id`, `discount`, `paid_amount`).
- `product_id` diurutkan sebelum lock/update di dalam transaksi untuk mencegah deadlock.
- Jika `idempotency_key` yang sama dikirim ulang, transaksi yang sudah tersimpan dikembalikan tanpa memotong stok kedua kali.
- Error internal database tidak boleh dibocorkan ke respons HTTP.

## 6. Milestone Implementasi
1. **Milestone 1** — `PRD_POS.md`, `AGENTS.md`, `CLAUDE.md`, skema migrasi SQLite & PostgreSQL (`categories`, `products`, `transactions`, `transaction_items` + `idempotency_key` + `barcode`), model Go, seeder awal, dan preset `SQLiteOptions()` / `PostgresOptions()` pada `CheckoutService`.
2. **Milestone 2** — CRUD Kategori & Produk (service, handler, route + unit test).
3. **Milestone 3** — Integrasi driver SQLite nyata, CLI migrasi/seed lokal, dan pengujian konkurensi checkout.
4. **Milestone 4** — Riwayat & detail transaksi (service, handler, route + test).
5. **Milestone 5** — Setup Inertia + React + TypeScript + Vite di `resources/` dan layar kasir POS (pencarian/scan barcode, keranjang, diskon, pembayaran, error `422`).
6. **Milestone 6** — Halaman manajemen kategori, produk, dan riwayat transaksi dengan helper format Rupiah.
7. **Milestone 7** — Struk thermal 58mm/80mm (`receipt_service.go` + `@media print`).
8. **Milestone 8** — Pengujian end-to-end & verifikasi cetak preview.
