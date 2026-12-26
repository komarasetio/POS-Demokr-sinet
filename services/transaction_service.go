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

// TransactionServiceOptions menyimpan opsi database-agnostic untuk TransactionService.
type TransactionServiceOptions struct {
	Placeholder PlaceholderStyle
	// Location menentukan zona waktu lokal saat mengonversi filter tanggal YYYY-MM-DD.
	Location *time.Location
}

// SQLiteTransactionOptions mengembalikan preset default untuk SQLite lokal.
func SQLiteTransactionOptions() TransactionServiceOptions {
	return TransactionServiceOptions{
		Placeholder: PlaceholderQuestion,
		Location:    time.Local,
	}
}

// PostgresTransactionOptions mengembalikan preset default untuk PostgreSQL produksi.
func PostgresTransactionOptions() TransactionServiceOptions {
	return TransactionServiceOptions{
		Placeholder: PlaceholderDollar,
		Location:    time.Local,
	}
}

// TransactionFilter menyimpan filter pencarian kode nota dan rentang tanggal riwayat transaksi.
type TransactionFilter struct {
	Search        string
	StartDate     string // format YYYY-MM-DD
	EndDate       string // format YYYY-MM-DD (inklusif)
	PaymentMethod string
}

// TransactionService menangani pembacaan daftar dan detail riwayat transaksi.
type TransactionService struct {
	db   *sql.DB
	opts TransactionServiceOptions
}

// NewTransactionService membuat instance TransactionService baru.
func NewTransactionService(db *sql.DB, opts ...TransactionServiceOptions) *TransactionService {
	cfg := SQLiteTransactionOptions()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	return &TransactionService{db: db, opts: cfg}
}

// List mengembalikan daftar transaksi terbaru berdasarkan pencarian kode nota dan filter tanggal.
func (s *TransactionService) List(ctx context.Context, filter TransactionFilter) ([]models.Transaction, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	startBound, endBound, err := parseTransactionDateRange(filter.StartDate, filter.EndDate, s.opts.Location)
	if err != nil {
		return nil, err
	}

	var where []string
	var args []any

	if q := strings.ToLower(strings.TrimSpace(filter.Search)); q != "" {
		where = append(where, "LOWER(invoice_number) LIKE ?")
		args = append(args, "%"+q+"%")
	}
	if pm := strings.ToLower(strings.TrimSpace(filter.PaymentMethod)); pm != "" {
		where = append(where, "LOWER(payment_method) = ?")
		args = append(args, pm)
	}
	if startBound != nil {
		if s.opts.Placeholder == PlaceholderDollar {
			where = append(where, "created_at >= ?")
			args = append(args, *startBound)
		} else {
			where = append(where, "substr(created_at, 1, 19) >= ?")
			args = append(args, startBound.UTC().Format("2006-01-02 15:04:05"))
		}
	}
	if endBound != nil {
		if s.opts.Placeholder == PlaceholderDollar {
			where = append(where, "created_at < ?")
			args = append(args, *endBound)
		} else {
			where = append(where, "substr(created_at, 1, 19) < ?")
			args = append(args, endBound.UTC().Format("2006-01-02 15:04:05"))
		}
	}

	query := `SELECT id, invoice_number, idempotency_key, subtotal, discount, total, paid_amount, change_amount, payment_method, status, notes, created_at, updated_at
		FROM transactions`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at DESC, id DESC"

	rows, err := s.db.QueryContext(ctx, rebindQuery(query, s.opts.Placeholder), args...)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat riwayat transaksi: %w", err)
	}
	defer rows.Close()

	list := make([]models.Transaction, 0)
	for rows.Next() {
		t, scanErr := scanTransactionRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("gagal membaca baris transaksi: %w", scanErr)
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal membaca hasil transaksi: %w", err)
	}
	return list, nil
}

// GetByID mengambil detail satu transaksi lengkap dengan snapshot seluruh item.
func (s *TransactionService) GetByID(ctx context.Context, id int64) (*models.Transaction, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}
	if id <= 0 {
		return nil, ErrNotFound
	}

	txQuery := rebindQuery(
		`SELECT id, invoice_number, idempotency_key, subtotal, discount, total, paid_amount, change_amount, payment_method, status, notes, created_at, updated_at
		 FROM transactions WHERE id = ?`,
		s.opts.Placeholder,
	)
	t, err := scanTransactionRow(s.db.QueryRowContext(ctx, txQuery, id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("gagal memuat transaksi %d: %w", id, err)
	}

	itemsQuery := rebindQuery(
		`SELECT id, transaction_id, product_id, product_name, unit_price, qty, subtotal, created_at, updated_at
		 FROM transaction_items WHERE transaction_id = ? ORDER BY id ASC`,
		s.opts.Placeholder,
	)
	rows, err := s.db.QueryContext(ctx, itemsQuery, t.ID)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat item transaksi %d: %w", id, err)
	}
	defer rows.Close()

	items := make([]models.TransactionItem, 0)
	for rows.Next() {
		var item models.TransactionItem
		var createdAt, updatedAt flexTime
		if err := rows.Scan(
			&item.ID, &item.TransactionID, &item.ProductID, &item.ProductName,
			&item.UnitPrice, &item.Qty, &item.Subtotal, &createdAt, &updatedAt,
		); err != nil {
			return nil, fmt.Errorf("gagal membaca item transaksi %d: %w", id, err)
		}
		item.CreatedAt = createdAt.Time
		item.UpdatedAt = updatedAt.Time
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal membaca daftar item transaksi %d: %w", id, err)
	}

	t.Items = items
	return &t, nil
}

type transactionScanner interface {
	Scan(dest ...any) error
}

func scanTransactionRow(row transactionScanner) (models.Transaction, error) {
	var t models.Transaction
	var idemKey sql.NullString
	var createdAt, updatedAt flexTime
	err := row.Scan(
		&t.ID, &t.InvoiceNumber, &idemKey, &t.Subtotal, &t.Discount, &t.Total,
		&t.PaidAmount, &t.ChangeAmount, &t.PaymentMethod, &t.Status, &t.Notes,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return models.Transaction{}, err
	}
	if idemKey.Valid {
		t.IdempotencyKey = idemKey.String
	}
	t.CreatedAt = createdAt.Time
	t.UpdatedAt = updatedAt.Time
	return t, nil
}

func parseTransactionDateRange(startRaw, endRaw string, loc *time.Location) (*time.Time, *time.Time, error) {
	fieldErrors := make(map[string]string)
	var startPtr, endPtr *time.Time

	startStr := strings.TrimSpace(startRaw)
	if startStr != "" {
		parsed, err := time.ParseInLocation("2006-01-02", startStr, loc)
		if err != nil {
			fieldErrors["start_date"] = "Format tanggal mulai harus YYYY-MM-DD."
		} else {
			u := parsed.UTC()
			startPtr = &u
		}
	}

	endStr := strings.TrimSpace(endRaw)
	if endStr != "" {
		parsed, err := time.ParseInLocation("2006-01-02", endStr, loc)
		if err != nil {
			fieldErrors["end_date"] = "Format tanggal akhir harus YYYY-MM-DD."
		} else {
			nextDay := parsed.AddDate(0, 0, 1).UTC()
			endPtr = &nextDay
		}
	}

	if startPtr != nil && endPtr != nil && !startPtr.Before(*endPtr) {
		fieldErrors["end_date"] = "Tanggal akhir tidak boleh lebih awal dari tanggal mulai."
	}

	if len(fieldErrors) > 0 {
		return nil, nil, NewValidationError("Filter tanggal tidak valid.", fieldErrors)
	}
	return startPtr, endPtr, nil
}
