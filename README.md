# Sistem Kasir (POS) — Laravel Go Style

Aplikasi **Point of Sale (POS)** full-stack yang dibangun dengan backend **Go** (mengikuti konvensi struktur `laravel/go` v0.5.0) dan frontend **Inertia + React + TypeScript + Vite + Tailwind CSS**, menggunakan **SQLite** untuk pengembangan lokal dan skema database-agnostic yang siap untuk **PostgreSQL** saat deploy.

---

## Fitur Utama

- **Kasir (POS) (`/pos`)**
  - Pencarian cepat produk (nama / SKU) dan dukungan scan barcode keyboard (`Enter` langsung masuk keranjang).
  - Filter kategori, keranjang belanja (`+` / `-` / ubah qty / hapus), diskon opsional (`Rp` nominal atau `%` persentase), pilihan metode bayar (`Cash`, `QRIS`, `Transfer`, `Card`), kalkulasi kembalian real-time, dan tombol nominal cepat.
  - **Checkout atomik & idempoten**: seluruh validasi, pengecekan stok, pengurangan stok bersyarat (`WHERE stock >= ?`), dan penyimpanan `transactions` + `transaction_items` berjalan di dalam satu transaksi database dengan proteksi `idempotency_key` dan pengurutan `product_id` anti-deadlock.
  - Penanganan error terstruktur (`HTTP 422`) berformat dot-notation untuk Inertia (`items.0.qty`, `paid_amount`, `discount`).
- **Manajemen Kategori & Produk (`/categories`, `/products`)**
  - CRUD lengkap dengan pencarian nama/SKU/barcode, filter kategori & status aktif, validasi keunikan SKU/barcode/slug, harga & stok non-negatif, serta proteksi hapus berbasis relasi (`ON DELETE RESTRICT`).
- **Riwayat Transaksi & Cetak Struk Thermal (`/transactions`, `/transactions/{id}`)**
  - Daftar nota dengan filter rentang tanggal, pencarian kode nota, dan metode pembayaran.
  - Modal detail item snapshot (harga dan nama produk saat transaksi terjadi tetap terjaga meski master produk diubah) serta halaman detail nota.
  - **Cetak Struk Thermal (`@media print`)** dengan toggle ukuran kertas **58mm** (default) dan **80mm**, font monospace, serta menyembunyikan elemen navigasi/tombol saat dicetak.
- **Presisi Keuangan**: Seluruh nominal disimpan dan dihitung sebagai integer `int64` (Rupiah bulat, tanpa `float64`).

---

## Stack Teknologi

| Lapisan | Teknologi |
| --- | --- |
| Backend | Go (`net/http`, `database/sql`) |
| Database (Lokal) | SQLite (`modernc.org/sqlite`, pure Go tanpa CGO) |
| Database (Produksi) | PostgreSQL (`services.PostgresOptions()`) |
| Frontend | Inertia.js (`@inertiajs/react`), React 19, TypeScript, Tailwind CSS v4, Vite 6 |

---

## Struktur Direktori

```text
├── cmd/server/                 # Entrypoint HTTP server (main.go)
├── database/
│   ├── migrations/             # Migrasi SQL kanonis/PostgreSQL (000001..000006)
│   ├── migrations/sqlite/      # Migrasi SQLite dengan PRAGMA foreign_keys = ON
│   ├── seeders/                # Seeder kategori & produk awal (idempoten)
│   └── sqlite.go               # Runner migrasi & seeder otomatis SQLite
├── models/                     # Struct model Go (Category, Product, Transaction, TransactionItem)
├── services/                   # Logika bisnis, validasi, transaksi atomik checkout & riwayat
├── handlers/                   # HTTP handler + renderer HTML/JSON kompatibel Inertia
├── routes/                     # Definisi route POS, Katalog, dan Transaksi (web.go)
├── resources/                  # Frontend Inertia + React + TypeScript + CSS thermal receipt
└── tests/                      # Pengujian integrasi end-to-end alur kritis
```

---

## Menjalankan di Lokal

### Prasyarat
- **Go** 1.24+ (teruji pada Go 1.27.4)
- **Node.js** 20+ & **npm**

### Langkah Menjalankan

1. **Install dependensi & build aset frontend** *(Node.js hanya dibutuhkan saat build aset)*:
   ```powershell
   npm install
   npm run build
   ```
2. **Jalankan 1 proses server Go** *(migrasi SQLite, seeder data awal, dan 3 akun demo berjalan otomatis ke `storage/pos.sqlite`)*:
   ```powershell
   go run ./cmd/server
   ```
3. **Buka di browser**:
   - Login: http://localhost:8080/login *(akun demo: `admin@pos.local` / `admin12345`, `barang@pos.local` / `barang12345`, `kasir@pos.local` / `kasir12345`)*
   - Kasir (POS): http://localhost:8080/pos
   - Manajemen Produk: http://localhost:8080/products
   - Manajemen Kategori: http://localhost:8080/categories
   - Riwayat Transaksi: http://localhost:8080/transactions
   - Laporan Penjualan (PDF): http://localhost:8080/reports

### Variabel Lingkungan Opsional
- `POS_ADDR` — alamat listen server (default `:8080`)
- `DATABASE_PATH` — path file SQLite (default `storage/pos.sqlite`)
- `STORE_NAME` — nama toko pada struk thermal (default `Toko Demokr@sinet`)
- `CASHIER_NAME` — nama kasir pada struk thermal (default `Kasir`)

---

## Menjalankan Pengujian

1. **Seluruh test backend & integrasi end-to-end** (termasuk `tests/`, `database/`, `handlers/`, `services/`):
   ```powershell
   go vet ./...
   go test -v ./...
   ```
2. **Type-check TypeScript & build produksi frontend**:
   ```powershell
   npm run build
   ```
