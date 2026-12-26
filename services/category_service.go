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

// CategoryServiceOptions menyimpan opsi database-agnostic untuk CategoryService.
type CategoryServiceOptions struct {
	Placeholder    PlaceholderStyle
	UseReturningID bool
	Now            func() time.Time
}

// SQLiteCategoryOptions mengembalikan preset default untuk SQLite lokal.
func SQLiteCategoryOptions() CategoryServiceOptions {
	return CategoryServiceOptions{
		Placeholder:    PlaceholderQuestion,
		UseReturningID: false,
	}
}

// PostgresCategoryOptions mengembalikan preset default untuk PostgreSQL produksi.
func PostgresCategoryOptions() CategoryServiceOptions {
	return CategoryServiceOptions{
		Placeholder:    PlaceholderDollar,
		UseReturningID: true,
	}
}

// CategoryFilter menyimpan parameter pencarian dan filter daftar kategori.
type CategoryFilter struct {
	Search   string
	IsActive *bool
}

// CategoryInput merepresentasikan payload tambah/ubah kategori.
type CategoryInput struct {
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`
	IsActive    *bool  `json:"is_active,omitempty"`
}

// CategoryService mengelola operasi CRUD kategori produk.
type CategoryService struct {
	db   *sql.DB
	opts CategoryServiceOptions
}

// NewCategoryService membuat instance CategoryService baru.
func NewCategoryService(db *sql.DB, opts ...CategoryServiceOptions) *CategoryService {
	cfg := SQLiteCategoryOptions()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &CategoryService{db: db, opts: cfg}
}

// List mengembalikan daftar kategori berdasarkan pencarian nama/slug dan status aktif.
func (s *CategoryService) List(ctx context.Context, filter CategoryFilter) ([]models.Category, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	var where []string
	var args []any

	if q := strings.ToLower(strings.TrimSpace(filter.Search)); q != "" {
		pattern := "%" + q + "%"
		where = append(where, "(LOWER(name) LIKE ? OR LOWER(slug) LIKE ?)")
		args = append(args, pattern, pattern)
	}
	if filter.IsActive != nil {
		where = append(where, "is_active = ?")
		args = append(args, *filter.IsActive)
	}

	query := "SELECT id, name, slug, description, is_active, created_at, updated_at FROM categories"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY name ASC, id ASC"

	rows, err := s.db.QueryContext(ctx, rebindQuery(query, s.opts.Placeholder), args...)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat daftar kategori: %w", err)
	}
	defer rows.Close()

	categories := make([]models.Category, 0)
	for rows.Next() {
		var c models.Category
		var createdAt, updatedAt flexTime
		if err := rows.Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsActive, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("gagal membaca baris kategori: %w", err)
		}
		c.CreatedAt = createdAt.Time
		c.UpdatedAt = updatedAt.Time
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal membaca hasil kategori: %w", err)
	}
	return categories, nil
}

// GetByID mengambil satu kategori berdasarkan ID.
func (s *CategoryService) GetByID(ctx context.Context, id int64) (*models.Category, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}
	if id <= 0 {
		return nil, ErrNotFound
	}

	query := rebindQuery(
		"SELECT id, name, slug, description, is_active, created_at, updated_at FROM categories WHERE id = ?",
		s.opts.Placeholder,
	)
	var c models.Category
	var createdAt, updatedAt flexTime
	err := s.db.QueryRowContext(ctx, query, id).Scan(&c.ID, &c.Name, &c.Slug, &c.Description, &c.IsActive, &createdAt, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("gagal memuat kategori %d: %w", id, err)
	}
	c.CreatedAt = createdAt.Time
	c.UpdatedAt = updatedAt.Time
	return &c, nil
}

// Create memvalidasi input dan menyimpan kategori baru.
func (s *CategoryService) Create(ctx context.Context, input CategoryInput) (*models.Category, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	name, slug, description, isActive, err := validateCategoryInput(input, true)
	if err != nil {
		return nil, err
	}

	exists, err := s.slugExists(ctx, slug, 0)
	if err != nil {
		return nil, fmt.Errorf("gagal memeriksa keunikan slug kategori: %w", err)
	}
	if exists {
		return nil, NewValidationError("Validasi kategori gagal.", map[string]string{
			"slug": fmt.Sprintf("Slug kategori '%s' sudah digunakan.", slug),
		})
	}

	now := s.opts.Now().UTC()
	cat := &models.Category{
		Name:        name,
		Slug:        slug,
		Description: description,
		IsActive:    isActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	baseQuery := `INSERT INTO categories (name, slug, description, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`
	args := []any{cat.Name, cat.Slug, cat.Description, cat.IsActive, cat.CreatedAt, cat.UpdatedAt}

	if s.opts.UseReturningID {
		err = s.db.QueryRowContext(ctx, rebindQuery(baseQuery+" RETURNING id", s.opts.Placeholder), args...).Scan(&cat.ID)
	} else {
		var res sql.Result
		res, err = s.db.ExecContext(ctx, rebindQuery(baseQuery, s.opts.Placeholder), args...)
		if err == nil {
			cat.ID, err = res.LastInsertId()
		}
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, NewValidationError("Validasi kategori gagal.", map[string]string{
				"slug": fmt.Sprintf("Slug kategori '%s' sudah digunakan.", slug),
			})
		}
		return nil, fmt.Errorf("gagal menyimpan kategori: %w", err)
	}
	return cat, nil
}

// Update memvalidasi input dan memperbarui data kategori.
func (s *CategoryService) Update(ctx context.Context, id int64, input CategoryInput) (*models.Category, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	existing, err := s.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	name, slug, description, isActive, err := validateCategoryInput(input, existing.IsActive)
	if err != nil {
		return nil, err
	}

	exists, err := s.slugExists(ctx, slug, id)
	if err != nil {
		return nil, fmt.Errorf("gagal memeriksa keunikan slug kategori: %w", err)
	}
	if exists {
		return nil, NewValidationError("Validasi kategori gagal.", map[string]string{
			"slug": fmt.Sprintf("Slug kategori '%s' sudah digunakan.", slug),
		})
	}

	now := s.opts.Now().UTC()
	query := rebindQuery(
		`UPDATE categories SET name = ?, slug = ?, description = ?, is_active = ?, updated_at = ? WHERE id = ?`,
		s.opts.Placeholder,
	)
	if _, err := s.db.ExecContext(ctx, query, name, slug, description, isActive, now, id); err != nil {
		if isUniqueViolation(err) {
			return nil, NewValidationError("Validasi kategori gagal.", map[string]string{
				"slug": fmt.Sprintf("Slug kategori '%s' sudah digunakan.", slug),
			})
		}
		return nil, fmt.Errorf("gagal memperbarui kategori %d: %w", id, err)
	}

	existing.Name = name
	existing.Slug = slug
	existing.Description = description
	existing.IsActive = isActive
	existing.UpdatedAt = now
	return existing, nil
}

// Delete menghapus kategori jika tidak sedang digunakan oleh produk mana pun.
func (s *CategoryService) Delete(ctx context.Context, id int64) error {
	if s.db == nil {
		return errors.New("koneksi database belum diinisialisasi")
	}

	if _, err := s.GetByID(ctx, id); err != nil {
		return err
	}

	var productCount int64
	countQuery := rebindQuery("SELECT COUNT(1) FROM products WHERE category_id = ?", s.opts.Placeholder)
	if err := s.db.QueryRowContext(ctx, countQuery, id).Scan(&productCount); err != nil {
		return fmt.Errorf("gagal memeriksa relasi produk kategori %d: %w", id, err)
	}
	if productCount > 0 {
		return NewValidationError("Kategori tidak dapat dihapus.", map[string]string{
			"category": fmt.Sprintf("Kategori tidak dapat dihapus karena masih digunakan oleh %d produk.", productCount),
		})
	}

	deleteQuery := rebindQuery("DELETE FROM categories WHERE id = ?", s.opts.Placeholder)
	res, err := s.db.ExecContext(ctx, deleteQuery, id)
	if err != nil {
		if isForeignKeyViolation(err) {
			return NewValidationError("Kategori tidak dapat dihapus.", map[string]string{
				"category": "Kategori tidak dapat dihapus karena masih digunakan oleh produk.",
			})
		}
		return fmt.Errorf("gagal menghapus kategori %d: %w", id, err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *CategoryService) slugExists(ctx context.Context, slug string, excludeID int64) (bool, error) {
	query := "SELECT COUNT(1) FROM categories WHERE LOWER(slug) = LOWER(?)"
	args := []any{slug}
	if excludeID > 0 {
		query += " AND id <> ?"
		args = append(args, excludeID)
	}
	var count int64
	if err := s.db.QueryRowContext(ctx, rebindQuery(query, s.opts.Placeholder), args...).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func validateCategoryInput(input CategoryInput, defaultActive bool) (name, slug, description string, isActive bool, err error) {
	fieldErrors := make(map[string]string)

	name = strings.TrimSpace(input.Name)
	if name == "" {
		fieldErrors["name"] = "Nama kategori wajib diisi."
	} else if len(name) > 120 {
		fieldErrors["name"] = "Nama kategori maksimal 120 karakter."
	}

	rawSlug := strings.TrimSpace(input.Slug)
	if rawSlug == "" {
		slug = slugify(name)
	} else {
		slug = strings.ToLower(rawSlug)
	}
	if name != "" && slug == "" {
		fieldErrors["slug"] = "Slug kategori tidak dapat dibentuk dari nama yang diberikan."
	} else if slug != "" {
		if len(slug) > 140 {
			fieldErrors["slug"] = "Slug kategori maksimal 140 karakter."
		} else if !isValidSlug(slug) {
			fieldErrors["slug"] = "Slug hanya boleh berisi huruf kecil, angka, dan tanda hubung (-)."
		}
	}

	description = strings.TrimSpace(input.Description)
	isActive = boolValue(input.IsActive, defaultActive)

	if len(fieldErrors) > 0 {
		return "", "", "", false, NewValidationError("Data kategori tidak valid.", fieldErrors)
	}
	return name, slug, description, isActive, nil
}
