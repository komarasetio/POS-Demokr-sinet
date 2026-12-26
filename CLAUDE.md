# CLAUDE.md

Lihat [AGENTS.md](./AGENTS.md) untuk struktur direktori, perintah verifikasi, dan konvensi proyek POS ini.
Untuk spesifikasi fitur, aturan bisnis, dan batas cakupan MVP, baca [PRD_POS.md](./PRD_POS.md).

Catatan cepat:
- Seluruh nominal Rupiah menggunakan `int64` (tanpa float).
- Target DB lokal: SQLite (`services.SQLiteOptions()`); target deploy: PostgreSQL (`services.PostgresOptions()`).
- Jalankan `go vet ./...`, `go build ./...`, dan `go test -v ./...` setiap selesai mengubah kode Go.
- Jangan mengubah file konfigurasi auth atau fitur di luar cakupan MVP tanpa konfirmasi.
