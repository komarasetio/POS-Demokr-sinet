package seeders

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"pos/services"
)

// CategorySeed mendefinisikan data kategori awal untuk pengembangan lokal & pengujian.
type CategorySeed struct {
	Name        string
	Slug        string
	Description string
	IsActive    bool
}

// ProductSeed mendefinisikan data produk awal yang terhubung ke slug kategori.
type ProductSeed struct {
	CategorySlug string
	SKU          string
	Barcode      string
	Name         string
	Price        int64
	Stock        int64
	IsActive     bool
}

// DefaultCategories mengembalikan daftar kategori bawaan MVP POS.
func DefaultCategories() []CategorySeed {
	return []CategorySeed{
		{Name: "Minuman", Slug: "minuman", Description: "Kopi, teh, dan minuman dingin.", IsActive: true},
		{Name: "Makanan", Slug: "makanan", Description: "Makanan berat dan ringan.", IsActive: true},
		{Name: "Snack", Slug: "snack", Description: "Camilan kemasan siap jual.", IsActive: true},
	}
}

// DefaultProducts mengembalikan daftar produk bawaan MVP POS (nominal dalam Rupiah bulat).
func DefaultProducts() []ProductSeed {
	return []ProductSeed{
		{CategorySlug: "minuman", SKU: "MNM-001", Barcode: "8991001000011", Name: "Kopi Hitam", Price: 15000, Stock: 50, IsActive: true},
		{CategorySlug: "minuman", SKU: "MNM-002", Barcode: "8991001000028", Name: "Es Teh Manis", Price: 8000, Stock: 80, IsActive: true},
		{CategorySlug: "makanan", SKU: "MKN-001", Barcode: "8991002000018", Name: "Roti Bakar Cokelat", Price: 20000, Stock: 30, IsActive: true},
		{CategorySlug: "makanan", SKU: "MKN-002", Barcode: "8991002000025", Name: "Nasi Goreng Spesial", Price: 28000, Stock: 25, IsActive: true},
		{CategorySlug: "snack", SKU: "SNK-001", Barcode: "8991003000015", Name: "Keripik Kentang 60g", Price: 12000, Stock: 40, IsActive: true},
	}
}

// Seed menjalankan seeder kategori dan produk secara idempoten (aman dipanggil berulang kali)
// pada SQLite maupun PostgreSQL melalui ParameterStyle.
func Seed(ctx context.Context, db *sql.DB, style services.PlaceholderStyle) error {
	if db == nil {
		return errors.New("koneksi database belum diinisialisasi")
	}

	now := time.Now().UTC()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("gagal memulai transaksi seeder: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	categoryIDs := make(map[string]int64, len(DefaultCategories()))
	for _, cat := range DefaultCategories() {
		id, err := upsertCategory(ctx, tx, style, cat, now)
		if err != nil {
			return fmt.Errorf("gagal seed kategori %q: %w", cat.Slug, err)
		}
		categoryIDs[cat.Slug] = id
	}

	for _, prod := range DefaultProducts() {
		catID, ok := categoryIDs[prod.CategorySlug]
		if !ok {
			return fmt.Errorf("slug kategori %q untuk produk %q tidak ditemukan", prod.CategorySlug, prod.SKU)
		}
		if err := seedProductIfMissing(ctx, tx, style, prod, catID, now); err != nil {
			return fmt.Errorf("gagal seed produk %q: %w", prod.SKU, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("gagal commit seeder: %w", err)
	}
	return nil
}

func upsertCategory(ctx context.Context, tx *sql.Tx, style services.PlaceholderStyle, cat CategorySeed, now time.Time) (int64, error) {
	var id int64
	err := tx.QueryRowContext(
		ctx,
		rebind("SELECT id FROM categories WHERE slug = ?", style),
		cat.Slug,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}

	insertQuery := `INSERT INTO categories (name, slug, description, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`
	args := []any{cat.Name, cat.Slug, cat.Description, cat.IsActive, now, now}

	if style == services.PlaceholderDollar {
		err = tx.QueryRowContext(ctx, rebind(insertQuery+" RETURNING id", style), args...).Scan(&id)
		return id, err
	}

	res, err := tx.ExecContext(ctx, insertQuery, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func seedProductIfMissing(ctx context.Context, tx *sql.Tx, style services.PlaceholderStyle, prod ProductSeed, categoryID int64, now time.Time) error {
	var existingID int64
	err := tx.QueryRowContext(
		ctx,
		rebind("SELECT id FROM products WHERE sku = ?", style),
		prod.SKU,
	).Scan(&existingID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	var barcode sql.NullString
	if strings.TrimSpace(prod.Barcode) != "" {
		barcode = sql.NullString{String: strings.TrimSpace(prod.Barcode), Valid: true}
	}

	insertQuery := rebind(
		`INSERT INTO products (category_id, sku, barcode, name, price, stock, is_active, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		style,
	)
	_, err = tx.ExecContext(ctx, insertQuery, categoryID, prod.SKU, barcode, prod.Name, prod.Price, prod.Stock, prod.IsActive, now, now)
	return err
}

func rebind(query string, style services.PlaceholderStyle) string {
	if style != services.PlaceholderDollar {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 12)
	param := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(param))
			param++
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}
