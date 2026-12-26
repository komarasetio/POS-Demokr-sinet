# resources/ (Inertia + React + TypeScript + Vite)

Folder ini disiapkan mengikuti struktur `laravel/go` v0.5.0 untuk tahap frontend (Milestone 5–7):

```text
resources/
├── css/
│   └── receipt.css          # Preset @media print thermal 58mm & 80mm
└── js/
    ├── lib/
    │   └── currency.ts      # Helper format Rupiah (Intl.NumberFormat id-ID)
    ├── components/
    │   └── ThermalReceipt.tsx
    └── pages/
        ├── POS/
        │   └── Index.tsx        # Layar kasir, scan barcode keyboard, keranjang, diskon, bayar
        ├── Categories/
        │   └── Index.tsx        # CRUD kategori
        ├── Products/
        │   └── Index.tsx        # CRUD produk
        └── Transactions/
            └── Index.tsx        # Riwayat & detail transaksi
```

Belum ada dependensi npm/Vite yang dipasang pada Milestone 1 agar proyek Go tetap terisolasi dan terverifikasi bersih.
