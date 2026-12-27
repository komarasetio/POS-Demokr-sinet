package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	_ "modernc.org/sqlite"

	"pos/database/seeders"
	"pos/services"
)

// OpenAndMigrateSQLite membuka file SQLite (membuat foldernya jika belum ada),
// mengaktifkan PRAGMA foreign_keys & WAL, menjalankan migrasi di database/migrations/sqlite/,
// serta menjalankan seeder awal secara idempoten.
func OpenAndMigrateSQLite(ctx context.Context, dbPath, migrationsDir string) (*sql.DB, error) {
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("gagal membuat direktori database: %w", err)
		}
	}

	dsn := dbPath
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	// Aktifkan foreign keys, busy timeout, dan WAL pada setiap koneksi baru.
	dsn += sep + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("gagal membuka SQLite %q: %w", dbPath, err)
	}

	// SQLite bekerja paling stabil dengan satu koneksi penulis di mode lokal.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("gagal terhubung ke SQLite %q: %w", dbPath, err)
	}

	if err := runSQLiteMigrations(ctx, db, migrationsDir); err != nil {
		_ = db.Close()
		return nil, err
	}

	if err := seeders.Seed(ctx, db, services.PlaceholderQuestion); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("gagal menjalankan seeder SQLite: %w", err)
	}

	if err := seeders.SeedUsers(ctx, db, services.PlaceholderQuestion); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("gagal menjalankan seeder user SQLite: %w", err)
	}

	return db, nil
}

func runSQLiteMigrations(ctx context.Context, db *sql.DB, migrationsDir string) error {
	createTracker := `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`
	if _, err := db.ExecContext(ctx, createTracker); err != nil {
		return fmt.Errorf("gagal menyiapkan tabel schema_migrations: %w", err)
	}

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return fmt.Errorf("gagal membaca folder migrasi SQLite %q: %w", migrationsDir, err)
	}

	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		files = append(files, entry.Name())
	}
	sort.Strings(files)

	for _, name := range files {
		var alreadyApplied int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(1) FROM schema_migrations WHERE version = ?", name).Scan(&alreadyApplied); err != nil {
			return fmt.Errorf("gagal memeriksa migrasi %q: %w", name, err)
		}
		if alreadyApplied > 0 {
			continue
		}

		sqlBytes, err := os.ReadFile(filepath.Join(migrationsDir, name))
		if err != nil {
			return fmt.Errorf("gagal membaca file migrasi %q: %w", name, err)
		}

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("gagal memulai transaksi migrasi %q: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("gagal menjalankan migrasi %q: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES (?)", name); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("gagal mencatat migrasi %q: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("gagal commit migrasi %q: %w", name, err)
		}
	}

	return nil
}
