package services

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"pos/models"
)

// PlaceholderStyle menentukan gaya placeholder query SQL untuk kompatibilitas driver.
type PlaceholderStyle int

const (
	// PlaceholderQuestion memakai `?` (MySQL / SQLite).
	PlaceholderQuestion PlaceholderStyle = iota
	// PlaceholderDollar memakai `$1, $2, ...` (PostgreSQL).
	PlaceholderDollar
)

// CheckoutServiceOptions menyimpan konfigurasi opsional CheckoutService.
type CheckoutServiceOptions struct {
	// Placeholder menentukan format placeholder SQL (`?` atau `$1`).
	Placeholder PlaceholderStyle
	// UseForUpdate menambahkan `FOR UPDATE` saat membaca produk di dalam transaksi (Postgres/MySQL).
	UseForUpdate bool
	// UseReturningID memakai `INSERT ... RETURNING id` (Postgres) alih-alih LastInsertId (MySQL/SQLite).
	UseReturningID bool
	// Now memungkinkan injeksi waktu untuk pengujian deterministik.
	Now func() time.Time
	// GenerateInvoice memungkinkan kustomisasi format nomor invoice.
	GenerateInvoice func(now time.Time) string
}

// SQLiteOptions mengembalikan konfigurasi CheckoutService untuk pengembangan lokal SQLite.
func SQLiteOptions() CheckoutServiceOptions {
	return CheckoutServiceOptions{
		Placeholder:    PlaceholderQuestion,
		UseForUpdate:   false,
		UseReturningID: false,
	}
}

// PostgresOptions mengembalikan konfigurasi CheckoutService untuk deploy produksi PostgreSQL.
func PostgresOptions() CheckoutServiceOptions {
	return CheckoutServiceOptions{
		Placeholder:    PlaceholderDollar,
		UseForUpdate:   true,
		UseReturningID: true,
	}
}

const maxIdempotencyKeyLength = 128

// CheckoutItemInput merepresentasikan satu item pada permintaan checkout.
type CheckoutItemInput struct {
	ProductID int64 `json:"product_id"`
	Qty       int64 `json:"qty"`
}

// CheckoutRequest merepresentasikan payload checkout transaksi kasir.
type CheckoutRequest struct {
	Items           []CheckoutItemInput `json:"items"`
	Discount        int64               `json:"discount"`
	DiscountPercent float64             `json:"discount_percent"`
	PaidAmount      *int64              `json:"paid_amount,omitempty"`
	PaymentMethod   string              `json:"payment_method,omitempty"`
	IdempotencyKey  string              `json:"idempotency_key,omitempty"`
	Notes           string              `json:"notes,omitempty"`
}

// CheckoutService menangani validasi item, perhitungan nominal, pengecekan & pengurangan stok,
// serta penyimpanan transaksi dan item secara atomik di dalam satu transaksi database.
type CheckoutService struct {
	db   *sql.DB
	opts CheckoutServiceOptions
}

// NewCheckoutService membuat instance CheckoutService baru.
func NewCheckoutService(db *sql.DB, opts ...CheckoutServiceOptions) *CheckoutService {
	var cfg CheckoutServiceOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.GenerateInvoice == nil {
		cfg.GenerateInvoice = defaultInvoiceNumber
	}
	return &CheckoutService{
		db:   db,
		opts: cfg,
	}
}

type aggregatedItem struct {
	productID  int64
	qty        int64
	firstIndex int
}

// Checkout memvalidasi daftar item, menghitung subtotal/diskon/total, memeriksa dan mengurangi stok,
// serta menyimpan header transaksi dan seluruh item di dalam satu transaksi database.
func (s *CheckoutService) Checkout(ctx context.Context, req CheckoutRequest) (*models.Transaction, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	aggregated, paymentMethod, idempotencyKey, err := validateCheckoutInput(req)
	if err != nil {
		return nil, err
	}

	// Urutkan berdasarkan product_id untuk mencegah deadlock saat dua checkout
	// mengakses produk yang sama secara bersamaan dengan urutan berbeda.
	sort.Slice(aggregated, func(i, j int) bool {
		return aggregated[i].productID < aggregated[j].productID
	})

	now := s.opts.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("gagal memulai transaksi database: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	// Jika idempotency_key sudah pernah diproses, kembalikan transaksi lama tanpa memotong stok ulang.
	if idempotencyKey != "" {
		existing, findErr := s.findTransactionByIdempotencyKey(ctx, tx, idempotencyKey)
		if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
			return nil, fmt.Errorf("gagal memeriksa idempotency key: %w", findErr)
		}
		if findErr == nil {
			return existing, nil
		}
	}

	fieldErrors := make(map[string]string)
	productsByID := make(map[int64]models.Product, len(aggregated))
	var subtotal int64

	for _, item := range aggregated {
		product, qErr := s.fetchProduct(ctx, tx, item.productID)
		if qErr != nil {
			if errors.Is(qErr, sql.ErrNoRows) {
				fieldErrors[itemFieldKey(item.firstIndex, "product_id")] = fmt.Sprintf("Produk dengan ID %d tidak ditemukan.", item.productID)
				continue
			}
			return nil, fmt.Errorf("gagal memuat produk %d: %w", item.productID, qErr)
		}

		if !product.IsActive {
			fieldErrors[itemFieldKey(item.firstIndex, "product_id")] = fmt.Sprintf("Produk '%s' sedang tidak aktif.", product.Name)
			continue
		}
		if product.Stock < item.qty {
			fieldErrors[itemFieldKey(item.firstIndex, "qty")] = fmt.Sprintf(
				"Stok produk '%s' tidak mencukupi (tersedia: %d, diminta: %d).",
				product.Name, product.Stock, item.qty,
			)
			continue
		}

		lineSubtotal, overflow := multiplyInt64(product.Price, item.qty)
		if overflow {
			fieldErrors[itemFieldKey(item.firstIndex, "qty")] = fmt.Sprintf("Subtotal untuk produk '%s' melebihi batas nominal.", product.Name)
			continue
		}
		newSubtotal, overflow := addInt64(subtotal, lineSubtotal)
		if overflow {
			fieldErrors["items"] = "Total belanja melebihi batas nominal yang didukung."
			continue
		}

		subtotal = newSubtotal
		productsByID[item.productID] = product
	}

	if len(fieldErrors) > 0 {
		return nil, NewValidationError("Validasi stok atau produk gagal.", fieldErrors)
	}

	discount, discountErr := calculateDiscount(subtotal, req.Discount, req.DiscountPercent)
	if discountErr != "" {
		return nil, NewValidationError("Diskon tidak valid.", map[string]string{
			"discount": discountErr,
		})
	}

	total := subtotal - discount
	paidAmount := total
	var changeAmount int64
	if req.PaidAmount != nil {
		if *req.PaidAmount < total {
			return nil, NewValidationError("Pembayaran tidak mencukupi.", map[string]string{
				"paid_amount": fmt.Sprintf("Nominal pembayaran (%d) kurang dari total transaksi (%d).", *req.PaidAmount, total),
			})
		}
		paidAmount = *req.PaidAmount
		changeAmount = paidAmount - total
	}

	// Pengurangan stok atomik bersyarat (`WHERE stock >= qty`) sebagai pengaman ganda dari race condition.
	for _, item := range aggregated {
		affected, execErr := s.decrementStock(ctx, tx, item.productID, item.qty, now)
		if execErr != nil {
			return nil, fmt.Errorf("gagal mengurangi stok produk %d: %w", item.productID, execErr)
		}
		if affected == 0 {
			product := productsByID[item.productID]
			return nil, NewValidationError("Stok berubah saat proses checkout.", map[string]string{
				itemFieldKey(item.firstIndex, "qty"): fmt.Sprintf(
					"Stok produk '%s' tidak mencukupi saat transaksi diproses. Silakan coba lagi.",
					product.Name,
				),
			})
		}
	}

	transaction := &models.Transaction{
		InvoiceNumber:  s.opts.GenerateInvoice(now),
		IdempotencyKey: idempotencyKey,
		Subtotal:       subtotal,
		Discount:       discount,
		Total:          total,
		PaidAmount:     paidAmount,
		ChangeAmount:   changeAmount,
		PaymentMethod:  paymentMethod,
		Status:         models.TransactionStatusCompleted,
		Notes:          strings.TrimSpace(req.Notes),
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	txID, err := s.insertTransaction(ctx, tx, transaction)
	if err != nil {
		return nil, fmt.Errorf("gagal menyimpan transaksi: %w", err)
	}
	transaction.ID = txID

	items := make([]models.TransactionItem, 0, len(aggregated))
	for _, item := range aggregated {
		product := productsByID[item.productID]
		lineSubtotal := product.Price * item.qty
		txItem := models.TransactionItem{
			TransactionID: txID,
			ProductID:     product.ID,
			ProductName:   product.Name,
			UnitPrice:     product.Price,
			Qty:           item.qty,
			Subtotal:      lineSubtotal,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		itemID, insertErr := s.insertTransactionItem(ctx, tx, &txItem)
		if insertErr != nil {
			return nil, fmt.Errorf("gagal menyimpan item transaksi produk %d: %w", product.ID, insertErr)
		}
		txItem.ID = itemID
		items = append(items, txItem)
	}
	transaction.Items = items

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("gagal melakukan commit transaksi database: %w", err)
	}

	return transaction, nil
}

func validateCheckoutInput(req CheckoutRequest) ([]aggregatedItem, string, string, error) {
	fieldErrors := make(map[string]string)

	if len(req.Items) == 0 {
		fieldErrors["items"] = "Daftar item transaksi tidak boleh kosong."
	}

	indexByProductID := make(map[int64]int, len(req.Items))
	aggregated := make([]aggregatedItem, 0, len(req.Items))

	for i, item := range req.Items {
		if item.ProductID <= 0 {
			fieldErrors[itemFieldKey(i, "product_id")] = "Produk tidak valid."
		}
		if item.Qty <= 0 {
			fieldErrors[itemFieldKey(i, "qty")] = "Jumlah item harus lebih dari 0."
		}
		if item.ProductID <= 0 || item.Qty <= 0 {
			continue
		}

		if existingPos, ok := indexByProductID[item.ProductID]; ok {
			sum, overflow := addInt64(aggregated[existingPos].qty, item.Qty)
			if overflow {
				fieldErrors[itemFieldKey(i, "qty")] = "Jumlah total item melebihi batas."
				continue
			}
			aggregated[existingPos].qty = sum
			continue
		}

		indexByProductID[item.ProductID] = len(aggregated)
		aggregated = append(aggregated, aggregatedItem{
			productID:  item.ProductID,
			qty:        item.Qty,
			firstIndex: i,
		})
	}

	if req.Discount < 0 {
		fieldErrors["discount"] = "Nominal diskon tidak boleh negatif."
	}
	if math.IsNaN(req.DiscountPercent) || math.IsInf(req.DiscountPercent, 0) || req.DiscountPercent < 0 || req.DiscountPercent > 100 {
		fieldErrors["discount_percent"] = "Persentase diskon harus antara 0 dan 100."
	} else if req.Discount > 0 && req.DiscountPercent > 0 {
		fieldErrors["discount"] = "Gunakan salah satu: nominal diskon atau persentase diskon."
	}

	if req.PaidAmount != nil && *req.PaidAmount < 0 {
		fieldErrors["paid_amount"] = "Nominal pembayaran tidak boleh negatif."
	}

	paymentMethod := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if paymentMethod == "" {
		paymentMethod = models.PaymentMethodCash
	}
	switch paymentMethod {
	case models.PaymentMethodCash, models.PaymentMethodQRIS, models.PaymentMethodTransfer, models.PaymentMethodCard:
	default:
		fieldErrors["payment_method"] = "Metode pembayaran harus salah satu dari: cash, qris, transfer, card."
	}

	idempotencyKey := strings.TrimSpace(req.IdempotencyKey)
	if len(idempotencyKey) > maxIdempotencyKeyLength {
		fieldErrors["idempotency_key"] = fmt.Sprintf("Idempotency key maksimal %d karakter.", maxIdempotencyKeyLength)
	}

	if len(fieldErrors) > 0 {
		return nil, "", "", NewValidationError("Data checkout tidak valid.", fieldErrors)
	}

	return aggregated, paymentMethod, idempotencyKey, nil
}

func calculateDiscount(subtotal int64, fixedDiscount int64, percentDiscount float64) (int64, string) {
	if percentDiscount > 0 {
		computed := int64(math.Round(float64(subtotal) * percentDiscount / 100.0))
		if computed > subtotal {
			computed = subtotal
		}
		return computed, ""
	}
	if fixedDiscount > subtotal {
		return 0, fmt.Sprintf("Nominal diskon (%d) tidak boleh melebihi subtotal (%d).", fixedDiscount, subtotal)
	}
	return fixedDiscount, ""
}

func (s *CheckoutService) fetchProduct(ctx context.Context, tx *sql.Tx, productID int64) (models.Product, error) {
	query := "SELECT id, sku, name, price, stock, is_active FROM products WHERE id = ?"
	if s.opts.UseForUpdate {
		query += " FOR UPDATE"
	}
	query = s.rebind(query)

	var p models.Product
	err := tx.QueryRowContext(ctx, query, productID).Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive)
	return p, err
}

func (s *CheckoutService) decrementStock(ctx context.Context, tx *sql.Tx, productID, qty int64, now time.Time) (int64, error) {
	query := s.rebind("UPDATE products SET stock = stock - ?, updated_at = ? WHERE id = ? AND stock >= ?")
	res, err := tx.ExecContext(ctx, query, qty, now, productID, qty)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *CheckoutService) findTransactionByIdempotencyKey(ctx context.Context, tx *sql.Tx, key string) (*models.Transaction, error) {
	query := s.rebind(`SELECT id, invoice_number, idempotency_key, subtotal, discount, total, paid_amount, change_amount, payment_method, status, notes, created_at, updated_at
		FROM transactions WHERE idempotency_key = ?`)

	var t models.Transaction
	var idemKey sql.NullString
	var createdAt, updatedAt flexTime
	err := tx.QueryRowContext(ctx, query, key).Scan(
		&t.ID, &t.InvoiceNumber, &idemKey, &t.Subtotal, &t.Discount, &t.Total,
		&t.PaidAmount, &t.ChangeAmount, &t.PaymentMethod, &t.Status, &t.Notes,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return nil, err
	}
	if idemKey.Valid {
		t.IdempotencyKey = idemKey.String
	}
	t.CreatedAt = createdAt.Time
	t.UpdatedAt = updatedAt.Time

	itemsQuery := s.rebind(`SELECT id, transaction_id, product_id, product_name, unit_price, qty, subtotal, created_at, updated_at
		FROM transaction_items WHERE transaction_id = ? ORDER BY id ASC`)
	rows, err := tx.QueryContext(ctx, itemsQuery, t.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []models.TransactionItem
	for rows.Next() {
		var item models.TransactionItem
		var itemCreatedAt, itemUpdatedAt flexTime
		if err := rows.Scan(
			&item.ID, &item.TransactionID, &item.ProductID, &item.ProductName,
			&item.UnitPrice, &item.Qty, &item.Subtotal, &itemCreatedAt, &itemUpdatedAt,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = itemCreatedAt.Time
		item.UpdatedAt = itemUpdatedAt.Time
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	t.Items = items
	return &t, nil
}

func (s *CheckoutService) insertTransaction(ctx context.Context, tx *sql.Tx, t *models.Transaction) (int64, error) {
	var idemKey sql.NullString
	if t.IdempotencyKey != "" {
		idemKey = sql.NullString{String: t.IdempotencyKey, Valid: true}
	}
	baseQuery := `INSERT INTO transactions
		(invoice_number, idempotency_key, subtotal, discount, total, paid_amount, change_amount, payment_method, status, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	args := []any{
		t.InvoiceNumber, idemKey, t.Subtotal, t.Discount, t.Total, t.PaidAmount, t.ChangeAmount,
		t.PaymentMethod, t.Status, t.Notes, t.CreatedAt, t.UpdatedAt,
	}

	if s.opts.UseReturningID {
		var id int64
		query := s.rebind(baseQuery + " RETURNING id")
		if err := tx.QueryRowContext(ctx, query, args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	}

	res, err := tx.ExecContext(ctx, s.rebind(baseQuery), args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *CheckoutService) insertTransactionItem(ctx context.Context, tx *sql.Tx, item *models.TransactionItem) (int64, error) {
	baseQuery := `INSERT INTO transaction_items
		(transaction_id, product_id, product_name, unit_price, qty, subtotal, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	args := []any{
		item.TransactionID, item.ProductID, item.ProductName, item.UnitPrice,
		item.Qty, item.Subtotal, item.CreatedAt, item.UpdatedAt,
	}

	if s.opts.UseReturningID {
		var id int64
		query := s.rebind(baseQuery + " RETURNING id")
		if err := tx.QueryRowContext(ctx, query, args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	}

	res, err := tx.ExecContext(ctx, s.rebind(baseQuery), args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *CheckoutService) rebind(query string) string {
	if s.opts.Placeholder != PlaceholderDollar {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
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

func defaultInvoiceNumber(now time.Time) string {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("INV-%s-%d", now.Format("20060102"), now.UnixNano())
	}
	return fmt.Sprintf("INV-%s-%s", now.Format("20060102"), strings.ToUpper(hex.EncodeToString(raw[:])))
}

func addInt64(a, b int64) (int64, bool) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, true
	}
	if b < 0 && a < math.MinInt64-b {
		return 0, true
	}
	return a + b, false
}

func multiplyInt64(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, false
	}
	if a > 0 && b > 0 && a > math.MaxInt64/b {
		return 0, true
	}
	if a < 0 || b < 0 {
		return 0, true
	}
	return a * b, false
}
