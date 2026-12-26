# AGENTS.md — Panduan Proyek POS (Laravel Go Style)

Dokumen ini menjadi panduan utama bagi agen AI dan kontributor yang bekerja di repositori `D:\Antigravity\POS`.
Struktur direktori mengikuti konvensi `laravel/go` v0.5.0 dan disesuaikan dengan modul Go standard library yang saat ini aktif di repo ini.

## Struktur Direktori
- `PRD_POS.md` — kebutuhan produk, cakupan MVP, aturan bisnis, dan milestone.
- `cmd/server/` — entrypoint HTTP server (`main.go`).
- `database/migrations/` — migrasi SQL kanonis/PostgreSQL (`000001..000006`).
- `database/migrations/sqlite/` — migrasi SQLite lengkap dengan `PRAGMA foreign_keys = ON`.
- `database/seeders/` — seeder kategori & produk awal yang database-agnostic (`seeders.go`, `seeders.sql`).
- `models/` — struct model Go (`Category`, `Product`, `Transaction`, `TransactionItem`).
- `services/` — logika bisnis, validasi, transaksi atomik checkout, dan error terstruktur.
- `handlers/` — HTTP handler dengan format respons error kompatibel Inertia (`{ message, errors }`, `Vary: X-Inertia`).
- `routes/` — definisi route (`web.go`).
- `resources/` — area frontend Inertia + React + TypeScript + Vite (mulai diisi pada Milestone 5).

## Perintah Umum
```powershell
go vet ./...
go build ./...
go test -v ./...
```

## Konvensi Wajib
1. **Nominal uang = `int64` (Rupiah bulat)**. Jangan memakai `float64` untuk menyimpan harga, subtotal, diskon, total, bayar, atau kembalian. Format `"Rp ..."` hanya di layer presentasi/struk.
2. **Database-agnostic**: Pengembangan lokal memakai SQLite (`services.SQLiteOptions()`), deploy memakai PostgreSQL (`services.PostgresOptions()`). Hindari SQL spesifik driver di dalam `services/` kecuali melalui `CheckoutServiceOptions`.
3. **Checkout atomik & idempoten**: Pengurangan stok harus bersyarat (`WHERE stock >= ?`) di dalam transaksi DB, `product_id` diurutkan sebelum update untuk menghindari deadlock, dan `idempotency_key` dipakai mencegah transaksi ganda.
4. **Respons error Inertia**: Kembalikan HTTP `422` dengan peta `errors` dot-notation (mis. `items.0.qty`) dan header `Vary: X-Inertia`. Jangan membocorkan error SQL internal ke respons `500`.
5. **Batas perubahan**: Jangan mengubah konfigurasi auth atau file di luar alur POS tanpa permintaan eksplisit.
6. **Cakupan MVP**: Void/retur, pajak/PPN kompleks, dan cetak ESC/POS langsung ke hardware ditunda di luar MVP.
