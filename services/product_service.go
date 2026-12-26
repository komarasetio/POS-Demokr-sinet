package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"pos/models"
)

// ProductServiceOptions menyimpan opsi database-agnostic untuk ProductService.
type ProductServiceOptions struct {
	Placeholder    PlaceholderStyle
	UseReturningID bool
	Now            func() time.Time
}

// SQLiteProductOptions mengembalikan preset default untuk SQLite lokal.
func SQLiteProductOptions() ProductServiceOptions {
	return ProductServiceOptions{
		Placeholder:    PlaceholderQuestion,
		UseReturningID: false,
	}
}

// PostgresProductOptions mengembalikan preset default untuk PostgreSQL produksi.
func PostgresProductOptions() ProductServiceOptions {
	return ProductServiceOptions{
		Placeholder:    PlaceholderDollar,
		UseReturningID: true,
	}
}

// ProductFilter menyimpan parameter pencarian dan filter daftar produk.
type ProductFilter struct {
	Search     string
	CategoryID *int64
	IsActive   *bool
}

// ProductInput merepresentasikan payload tambah/ubah produk.
// Price dan Stock memakai pointer *int64 agar field wajib/negatif dapat divalidasi secara akurat.
type ProductInput struct {
	CategoryID *int64 `json:"category_id,omitempty"`
	SKU        string `json:"sku"`
	Barcode    string `json:"barcode,omitempty"`
	Name       string `json:"name"`
	Price      *int64 `json:"price"`
	Stock      *int64 `json:"stock"`
	IsActive   *bool  `json:"is_active,omitempty"`
}

// ProductService mengelola operasi CRUD produk.
type ProductService struct {
	db   *sql.DB
	opts ProductServiceOptions
}

// NewProductService membuat instance ProductService baru.
func NewProductService(db *sql.DB, opts ...ProductServiceOptions) *ProductService {
	cfg := SQLiteProductOptions()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &ProductService{db: db, opts: cfg}
}

// List mengembalikan daftar produk dengan pencarian nama/SKU/barcode serta filter kategori & status aktif.
func (s *ProductService) List(ctx context.Context, filter ProductFilter) ([]models.Product, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	var where []string
	var args []any

	if q := strings.ToLower(strings.TrimSpace(filter.Search)); q != "" {
		pattern := "%" + q + "%"
		where = append(where, "(LOWER(p.name) LIKE ? OR LOWER(p.sku) LIKE ? OR LOWER(COALESCE(p.barcode, '')) LIKE ?)")
		args = append(args, pattern, pattern, pattern)
	}
	if filter.CategoryID != nil && *filter.CategoryID > 0 {
		where = append(where, "p.category_id = ?")
		args = append(args, *filter.CategoryID)
	}
	if filter.IsActive != nil {
		where = append(where, "p.is_active = ?")
		args = append(args, *filter.IsActive)
	}

	query := `SELECT p.id, p.category_id, p.sku, p.barcode, p.name, p.price, p.stock, p.is_active, p.created_at, p.updated_at,
		c.id, c.name, c.slug
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY p.name ASC, p.id ASC"

	rows, err := s.db.QueryContext(ctx, rebindQuery(query, s.opts.Placeholder), args...)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar produk: %w", err)
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		p, scanErr := scanProductWithCategory(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("gagal membaca baris produk: %w", scanErr)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal membaca hasil produk: %w", err)
	}
	return products, nil
}

// GetByID mengambil satu produk beserta relasi kategori berdasarkan ID.
func (s *ProductService) GetByID(ctx context.Context, id int64) (*models.Product, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}
	if id <= 0 {
		return nil, ErrNotFound
	}

	query := rebindQuery(
		`SELECT p.id, p.category_id, p.sku, p.barcode, p.name, p.price, p.stock, p.is_active, p.created_at, p.updated_at,
		 c.id, c.name, c.slug
		 FROM products p
		 LEFT JOIN categories c ON c.id = p.category_id
		 WHERE p.id = ?`,
		s.opts.Placeholder,
	)

	row := s.db.QueryRowContext(ctx, query, id)
	p, err := scanProductWithCategory(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("gagal memuat produk %d: %w", id, err)
	}
	return &p, nil
}

// Create memvalidasi input dan menyimpan produk baru.
func (s *ProductService) Create(ctx context.Context, input ProductInput) (*models.Product, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	cleaned, err := validateProductInput(input, true)
	if err != nil {
		return nil, err
	}
	if err := s.validateProductReferences(ctx, cleaned, 0); err != nil {
		return nil, err
	}

	now := s.opts.Now().UTC()
	var categoryID sql.NullInt64
	if cleaned.categoryID != nil {
		categoryID = sql.NullInt64{Int64: *cleaned.categoryID, Valid: true}
	}
	var barcode sql.NullString
	if cleaned.barcode != "" {
		barcode = sql.NullString{String: cleaned.barcode, Valid: true}
	}

	baseQuery := `INSERT INTO products (category_id, sku, barcode, name, price, stock, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	args := []any{categoryID, cleaned.sku, barcode, cleaned.name, cleaned.price, cleaned.stock, cleaned.isActive, now, now}

	var id int64
	if s.opts.UseReturningID {
		err = s.db.QueryRowContext(ctx, rebindQuery(baseQuery+" RETURNING id", s.opts.Placeholder), args...).Scan(&id)
	} else {
		var res sql.Result
		res, err = s.db.ExecContext(ctx, rebindQuery(baseQuery, s.opts.Placeholder), args...)
		if err == nil {
			id, err = res.LastInsertId()
		}
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, NewValidationError("Validasi produk gagal.", mapUniqueProductError(err, cleaned.sku, cleaned.barcode))
		}
		if isForeignKeyViolation(err) {
			return nil, NewValidationError("Validasi produk gagal.", map[string]string{
				"category_id": "Kategori yang dipilih tidak ditemukan.",
			})
		}
		return nil, fmt.Errorf("gagal menyimpan produk: %w", err)
	}

	return s.GetByID(ctx, id)
}

// Update memvalidasi input dan memperbarui data produk.
func (s *ProductService) Update(ctx context.Context, id int64, input ProductInput) (*models.Product, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	existing, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	cleaned, err := validateProductInput(input, existing.IsActive)
	if err != nil {
		return nil, err
	}
	if err := s.validateProductReferences(ctx, cleaned, id); err != nil {
		return nil, err
	}

	var categoryID sql.NullInt64
	if cleaned.categoryID != nil {
		categoryID = sql.NullInt64{Int64: *cleaned.categoryID, Valid: true}
	}
	var barcode sql.NullString
	if cleaned.barcode != "" {
		barcode = sql.NullString{String: cleaned.barcode, Valid: true}
	}

	now := s.opts.Now().UTC()
	query := rebindQuery(
		`UPDATE products
		 SET category_id = ?, sku = ?, barcode = ?, name = ?, price = ?, stock = ?, is_active = ?, updated_at = ?
		 WHERE id = ?`,
		s.opts.Placeholder,
	)
	if _, err := s.db.ExecContext(ctx, query, categoryID, cleaned.sku, barcode, cleaned.name, cleaned.price, cleaned.stock, cleaned.isActive, now, id); err != nil {
		if isUniqueViolation(err) {
			return nil, NewValidationError("Validasi produk gagal.", mapUniqueProductError(err, cleaned.sku, cleaned.barcode))
		}
		if isForeignKeyViolation(err) {
			return nil, NewValidationError("Validasi produk gagal.", map[string]string{
				"category_id": "Kategori yang dipilih tidak ditemukan.",
			})
		}
		return nil, fmt.Errorf("gagal memperbarui produk %d: %w", id, err)
	}

	return s.GetByID(ctx, id)
}

// Delete menghapus produk jika belum pernah tercatat pada riwayat transaksi.
func (s *ProductService) Delete(ctx context.Context, id int64) error {
	if s.db == nil {
		return errors.New("koneksi database belum diinisialisasi")
	}

	if _, err := s.GetByID(ctx, id); err != nil {
		return err
	}

	var usageCount int64
	countQuery := rebindQuery("SELECT COUNT(1) FROM transaction_items WHERE product_id = ?", s.opts.Placeholder)
	if err := s.db.QueryRowContext(ctx, countQuery, id).Scan(&usageCount); err != nil {
		return fmt.Errorf("gagal memeriksa riwayat transaksi produk %d: %w", id, err)
	}
	if usageCount > 0 {
		return NewValidationError("Produk tidak dapat dihapus.", map[string]string{
			"product": "Produk tidak dapat dihapus karena sudah tercatat pada riwayat transaksi. Nonaktifkan produk sebagai alternatif.",
		})
	}

	deleteQuery := rebindQuery("DELETE FROM products WHERE id = ?", s.opts.Placeholder)
	res, err := s.db.ExecContext(ctx, deleteQuery, id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return NewValidationError("Produk tidak dapat dihapus.", map[string]string{
				"product": "Produk tidak dapat dihapus karena sudah tercatat pada riwayat transaksi.",
			})
		}
		return fmt.Errorf("gagal menghapus produk %d: %w", id, err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

type validatedProduct struct {
	categoryID *int64
	sku        string
	barcode    string
	name       string
	price      int64
	stock      int64
	isActive   bool
}

func validateProductInput(input ProductInput, defaultActive bool) (validatedProduct, error) {
	fieldErrors := make(map[string]string)

	name := strings.TrimSpace(input.Name)
	if name == "" {
		fieldErrors["name"] = "Nama produk wajib diisi."
	} else if len(name) > 255 {
		fieldErrors["name"] = "Nama produk maksimal 255 karakter."
	}

	sku := strings.TrimSpace(input.SKU)
	if sku == "" {
		fieldErrors["sku"] = "SKU produk wajib diisi."
	} else if len(sku) > 64 {
		fieldErrors["sku"] = "SKU produk maksimal 64 karakter."
	}

	barcode := strings.TrimSpace(input.Barcode)
	if len(barcode) > 64 {
		fieldErrors["barcode"] = "Barcode maksimal 64 karakter."
	}

	var price int64
	if input.Price == nil {
		fieldErrors["price"] = "Harga jual wajib diisi."
	} else if *input.Price < 0 {
		fieldErrors["price"] = "Harga jual tidak boleh negatif."
	} else {
		price = *input.Price
	}

	var stock int64
	if input.Stock != nil {
		if *input.Stock < 0 {
			fieldErrors["stock"] = "Stok tidak boleh negatif."
		} else {
			stock = *input.Stock
		}
	}

	var categoryID *int64
	if input.CategoryID != nil && *input.CategoryID != 0 {
		if *input.CategoryID < 0 {
			fieldErrors["category_id"] = "Kategori tidak valid."
		} else {
			idCopy := *input.CategoryID
			categoryID = &idCopy
		}
	}

	if len(fieldErrors) > 0 {
		return validatedProduct{}, NewValidationError("Data produk tidak valid.", fieldErrors)
	}

	return validatedProduct{
		categoryID: categoryID,
		sku:        sku,
		barcode:    barcode,
		name:       name,
		price:      price,
		stock:      stock,
		isActive:   boolValue(input.IsActive, defaultActive),
	}, nil
}

func (s *ProductService) validateProductReferences(ctx context.Context, p validatedProduct, excludeID int64) error {
	fieldErrors := make(map[string]string)

	if p.categoryID != nil {
		var catCount int64
		catQuery := rebindQuery("SELECT COUNT(1) FROM categories WHERE id = ?", s.opts.Placeholder)
		if err := s.db.QueryRowContext(ctx, catQuery, *p.categoryID).Scan(&catCount); err != nil {
			return fmt.Errorf("gagal memvalidasi kategori %d: %w", *p.categoryID, err)
		}
		if catCount == 0 {
			fieldErrors["category_id"] = "Kategori yang dipilih tidak ditemukan."
		}
	}

	skuQuery := "SELECT COUNT(1) FROM products WHERE LOWER(sku) = LOWER(?)"
	skuArgs := []any{p.sku}
	if excludeID > 0 {
		skuQuery += " AND id <> ?"
		skuArgs = append(skuArgs, excludeID)
	}
	var skuCount int64
	if err := s.db.QueryRowContext(ctx, rebindQuery(skuQuery, s.opts.Placeholder), skuArgs...).Scan(&skuCount); err != nil {
		return fmt.Errorf("gagal memeriksa keunikan SKU: %w", err)
	}
	if skuCount > 0 {
		fieldErrors["sku"] = fmt.Sprintf("SKU '%s' sudah digunakan.", p.sku)
	}

	if p.barcode != "" {
		barcodeQuery := "SELECT COUNT(1) FROM products WHERE barcode = ?"
		barcodeArgs := []any{p.barcode}
		if excludeID > 0 {
			barcodeQuery += " AND id <> ?"
			barcodeArgs = append(barcodeArgs, excludeID)
		}
		var barcodeCount int64
		if err := s.db.QueryRowContext(ctx, rebindQuery(barcodeQuery, s.opts.Placeholder), barcodeArgs...).Scan(&barcodeCount); err != nil {
			return fmt.Errorf("gagal memeriksa keunikan barcode: %w", err)
		}
		if barcodeCount > 0 {
			fieldErrors["barcode"] = fmt.Sprintf("Barcode '%s' sudah digunakan.", p.barcode)
		}
	}

	if len(fieldErrors) > 0 {
		return NewValidationError("Validasi produk gagal.", fieldErrors)
	}
	return nil
}

func mapUniqueProductError(err error, sku, barcode string) map[string]string {
	msg := strings.ToLower(err.Error())
	if barcode != "" && strings.Contains(msg, "barcode") {
		return map[string]string{"barcode": fmt.Sprintf("Barcode '%s' sudah digunakan.", barcode)}
	}
	return map[string]string{"sku": fmt.Sprintf("SKU '%s' sudah digunakan.", sku)}
}

type productScanner interface {
	Scan(dest ...any) error
}

func scanProductWithCategory(row productScanner) (models.Product, error) {
	var p models.Product
	var catID sql.NullInt64
	var barcode sql.NullString
	var joinedCatID sql.NullInt64
	var joinedCatName sql.NullString
	var joinedCatSlug sql.NullString

	var createdAt, updatedAt flexTime
	err := row.Scan(
		&p.ID, &catID, &p.SKU, &barcode, &p.Name, &p.Price, &p.Stock, &p.IsActive, &createdAt, &updatedAt,
		&joinedCatID, &joinedCatName, &joinedCatSlug,
	)
	if err != nil {
		return models.Product{}, err
	}
	p.CreatedAt = createdAt.Time
	p.UpdatedAt = updatedAt.Time
	if catID.Valid {
		v := catID.Int64
		p.CategoryID = &v
	}
	if barcode.Valid {
		p.Barcode = barcode.String
	}
	if joinedCatID.Valid {
		p.Category = &models.Category{
			ID:   joinedCatID.Int64,
			Name: joinedCatName.String,
			Slug: joinedCatSlug.String,
		}
	}
	return p, nil
}
