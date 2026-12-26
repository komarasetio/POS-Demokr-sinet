package services

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"pos/models"
)

// --- In-memory database/sql/driver untuk menguji transaksi SQL nyata tanpa CGO ---

type memState struct {
	mu               sync.Mutex
	products         map[int64]models.Product
	transactions     map[int64]models.Transaction
	transactionItems map[int64]models.TransactionItem
	nextTxID         int64
	nextItemID       int64
	failInsertItem   bool
	commitCount      int
	rollbackCount    int
}

func newMemState(products ...models.Product) *memState {
	st := &memState{
		products:         make(map[int64]models.Product, len(products)),
		transactions:     make(map[int64]models.Transaction),
		transactionItems: make(map[int64]models.TransactionItem),
	}
	for _, p := range products {
		st.products[p.ID] = p
	}
	return st
}

func (s *memState) clone() *memState {
	c := &memState{
		products:         make(map[int64]models.Product, len(s.products)),
		transactions:     make(map[int64]models.Transaction, len(s.transactions)),
		transactionItems: make(map[int64]models.TransactionItem, len(s.transactionItems)),
		nextTxID:         s.nextTxID,
		nextItemID:       s.nextItemID,
		failInsertItem:   s.failInsertItem,
	}
	for k, v := range s.products {
		c.products[k] = v
	}
	for k, v := range s.transactions {
		c.transactions[k] = v
	}
	for k, v := range s.transactionItems {
		c.transactionItems[k] = v
	}
	return c
}

type memConnector struct {
	state *memState
}

func (c *memConnector) Connect(context.Context) (driver.Conn, error) {
	return &memConn{live: c.state}, nil
}

func (c *memConnector) Driver() driver.Driver { return nil }

type memConn struct {
	live   *memState
	staged *memState
	inTx   bool
}

func (c *memConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *memConn) Close() error                        { return nil }
func (c *memConn) Begin() (driver.Tx, error)           { return c.BeginTx(context.Background(), driver.TxOptions{}) }

func (c *memConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	c.live.mu.Lock()
	c.staged = c.live.clone()
	c.live.mu.Unlock()
	c.inTx = true
	return &memTx{conn: c}, nil
}

func (c *memConn) activeState() *memState {
	if c.inTx && c.staged != nil {
		return c.staged
	}
	return c.live
}

func (c *memConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	st := c.activeState()
	switch {
	case strings.Contains(query, "FROM products WHERE id ="):
		productID := args[0].Value.(int64)
		p, ok := st.products[productID]
		if !ok {
			return &memRows{cols: []string{"id", "sku", "name", "price", "stock", "is_active"}}, nil
		}
		return &memRows{
			cols: []string{"id", "sku", "name", "price", "stock", "is_active"},
			rows: [][]driver.Value{{p.ID, p.SKU, p.Name, p.Price, p.Stock, p.IsActive}},
		}, nil
	case strings.Contains(query, "FROM transactions WHERE idempotency_key ="):
		key := args[0].Value.(string)
		cols := []string{"id", "invoice_number", "idempotency_key", "subtotal", "discount", "total", "paid_amount", "change_amount", "payment_method", "status", "notes", "created_at", "updated_at"}
		for _, t := range st.transactions {
			if t.IdempotencyKey == key {
				var idemVal driver.Value
				if t.IdempotencyKey != "" {
					idemVal = t.IdempotencyKey
				}
				return &memRows{
					cols: cols,
					rows: [][]driver.Value{{
						t.ID, t.InvoiceNumber, idemVal, t.Subtotal, t.Discount, t.Total,
						t.PaidAmount, t.ChangeAmount, t.PaymentMethod, t.Status, t.Notes,
						t.CreatedAt, t.UpdatedAt,
					}},
				}, nil
			}
		}
		return &memRows{cols: cols}, nil
	case strings.Contains(query, "FROM transaction_items WHERE transaction_id ="):
		txID := args[0].Value.(int64)
		cols := []string{"id", "transaction_id", "product_id", "product_name", "unit_price", "qty", "subtotal", "created_at", "updated_at"}
		var rows [][]driver.Value
		for _, item := range st.transactionItems {
			if item.TransactionID == txID {
				rows = append(rows, []driver.Value{
					item.ID, item.TransactionID, item.ProductID, item.ProductName,
					item.UnitPrice, item.Qty, item.Subtotal, item.CreatedAt, item.UpdatedAt,
				})
			}
		}
		return &memRows{cols: cols, rows: rows}, nil
	case strings.Contains(query, "INSERT INTO transactions") && strings.Contains(query, "RETURNING id"):
		id, err := execInsertTx(st, args)
		if err != nil {
			return nil, err
		}
		return &memRows{cols: []string{"id"}, rows: [][]driver.Value{{id}}}, nil
	case strings.Contains(query, "INSERT INTO transaction_items") && strings.Contains(query, "RETURNING id"):
		id, err := execInsertItem(st, args)
		if err != nil {
			return nil, err
		}
		return &memRows{cols: []string{"id"}, rows: [][]driver.Value{{id}}}, nil
	default:
		return nil, errors.New("unexpected query: " + query)
	}
}

func (c *memConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	st := c.activeState()
	switch {
	case strings.Contains(query, "UPDATE products SET stock = stock -"):
		qty := args[0].Value.(int64)
		updatedAt := args[1].Value.(time.Time)
		productID := args[2].Value.(int64)
		minStock := args[3].Value.(int64)
		p, ok := st.products[productID]
		if !ok || p.Stock < minStock {
			return memResult{rowsAffected: 0}, nil
		}
		p.Stock -= qty
		p.UpdatedAt = updatedAt
		st.products[productID] = p
		return memResult{rowsAffected: 1}, nil
	case strings.Contains(query, "INSERT INTO transactions"):
		id, err := execInsertTx(st, args)
		if err != nil {
			return nil, err
		}
		return memResult{lastInsertID: id, rowsAffected: 1}, nil
	case strings.Contains(query, "INSERT INTO transaction_items"):
		id, err := execInsertItem(st, args)
		if err != nil {
			return nil, err
		}
		return memResult{lastInsertID: id, rowsAffected: 1}, nil
	default:
		return nil, errors.New("unexpected exec: " + query)
	}
}

func execInsertTx(st *memState, args []driver.NamedValue) (int64, error) {
	st.nextTxID++
	id := st.nextTxID
	var idemKey string
	if s, ok := args[1].Value.(string); ok {
		idemKey = s
	}
	st.transactions[id] = models.Transaction{
		ID:             id,
		InvoiceNumber:  args[0].Value.(string),
		IdempotencyKey: idemKey,
		Subtotal:       args[2].Value.(int64),
		Discount:       args[3].Value.(int64),
		Total:          args[4].Value.(int64),
		PaidAmount:     args[5].Value.(int64),
		ChangeAmount:   args[6].Value.(int64),
		PaymentMethod:  args[7].Value.(string),
		Status:         args[8].Value.(string),
		Notes:          args[9].Value.(string),
		CreatedAt:      args[10].Value.(time.Time),
		UpdatedAt:      args[11].Value.(time.Time),
	}
	return id, nil
}

func execInsertItem(st *memState, args []driver.NamedValue) (int64, error) {
	if st.failInsertItem {
		return 0, errors.New("simulated insert transaction_item failure")
	}
	st.nextItemID++
	id := st.nextItemID
	st.transactionItems[id] = models.TransactionItem{
		ID:            id,
		TransactionID: args[0].Value.(int64),
		ProductID:     args[1].Value.(int64),
		ProductName:   args[2].Value.(string),
		UnitPrice:     args[3].Value.(int64),
		Qty:           args[4].Value.(int64),
		Subtotal:      args[5].Value.(int64),
		CreatedAt:     args[6].Value.(time.Time),
		UpdatedAt:     args[7].Value.(time.Time),
	}
	return id, nil
}

type memTx struct {
	conn *memConn
}

func (t *memTx) Commit() error {
	t.conn.live.mu.Lock()
	defer t.conn.live.mu.Unlock()
	t.conn.live.products = t.conn.staged.products
	t.conn.live.transactions = t.conn.staged.transactions
	t.conn.live.transactionItems = t.conn.staged.transactionItems
	t.conn.live.nextTxID = t.conn.staged.nextTxID
	t.conn.live.nextItemID = t.conn.staged.nextItemID
	t.conn.live.commitCount++
	t.conn.staged = nil
	t.conn.inTx = false
	return nil
}

func (t *memTx) Rollback() error {
	t.conn.live.mu.Lock()
	defer t.conn.live.mu.Unlock()
	t.conn.live.rollbackCount++
	t.conn.staged = nil
	t.conn.inTx = false
	return nil
}

type memResult struct {
	lastInsertID int64
	rowsAffected int64
}

func (r memResult) LastInsertId() (int64, error) { return r.lastInsertID, nil }
func (r memResult) RowsAffected() (int64, error) { return r.rowsAffected, nil }

type memRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *memRows) Columns() []string { return r.cols }
func (r *memRows) Close() error      { return nil }
func (r *memRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func openMemDB(state *memState) *sql.DB {
	return sql.OpenDB(&memConnector{state: state})
}

func int64Ptr(v int64) *int64 { return &v }

// --- Pengujian CheckoutService ---

func TestCheckoutSuccessFixedDiscountAndStockDeduction(t *testing.T) {
	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Kopi Hitam", Price: 15000, Stock: 10, IsActive: true},
		models.Product{ID: 2, SKU: "SKU-002", Name: "Roti Bakar", Price: 20000, Stock: 5, IsActive: true},
	)
	db := openMemDB(state)
	defer db.Close()

	fixedNow := time.Date(2026, 12, 26, 7, 30, 0, 0, time.UTC)
	svc := NewCheckoutService(db, CheckoutServiceOptions{
		Now:             func() time.Time { return fixedNow },
		GenerateInvoice: func(time.Time) string { return "INV-TEST-001" },
	})

	tx, err := svc.Checkout(context.Background(), CheckoutRequest{
		Items: []CheckoutItemInput{
			{ProductID: 2, Qty: 1},
			{ProductID: 1, Qty: 2},
			{ProductID: 1, Qty: 1}, // duplikat harus digabung -> total qty produk 1 = 3
		},
		Discount:      5000,
		PaidAmount:    int64Ptr(100000),
		PaymentMethod: "cash",
		Notes:         "Tanpa gula",
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}

	// Subtotal: (3 * 15000) + (1 * 20000) = 65000, Diskon: 5000, Total: 60000, Kembalian: 40000
	if tx.InvoiceNumber != "INV-TEST-001" {
		t.Fatalf("unexpected invoice: %s", tx.InvoiceNumber)
	}
	if tx.Subtotal != 65000 || tx.Discount != 5000 || tx.Total != 60000 || tx.ChangeAmount != 40000 {
		t.Fatalf("unexpected amounts: subtotal=%d discount=%d total=%d change=%d",
			tx.Subtotal, tx.Discount, tx.Total, tx.ChangeAmount)
	}
	if len(tx.Items) != 2 {
		t.Fatalf("expected 2 merged items, got %d", len(tx.Items))
	}
	if state.products[1].Stock != 7 || state.products[2].Stock != 4 {
		t.Fatalf("unexpected remaining stock: p1=%d p2=%d", state.products[1].Stock, state.products[2].Stock)
	}
	if len(state.transactions) != 1 || len(state.transactionItems) != 2 {
		t.Fatalf("unexpected persisted counts: tx=%d items=%d", len(state.transactions), len(state.transactionItems))
	}
	if state.commitCount != 1 || state.rollbackCount != 0 {
		t.Fatalf("expected 1 commit and 0 rollback, got commit=%d rollback=%d", state.commitCount, state.rollbackCount)
	}
}

func TestCheckoutSuccessPercentDiscountAndDollarPlaceholder(t *testing.T) {
	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Teh Tarik", Price: 12000, Stock: 4, IsActive: true},
	)
	db := openMemDB(state)
	defer db.Close()

	svc := NewCheckoutService(db, CheckoutServiceOptions{
		Placeholder:    PlaceholderDollar,
		UseForUpdate:   true,
		UseReturningID: true,
	})

	tx, err := svc.Checkout(context.Background(), CheckoutRequest{
		Items:           []CheckoutItemInput{{ProductID: 1, Qty: 2}},
		DiscountPercent: 10,
		PaymentMethod:   "QRIS",
	})
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}

	if tx.Subtotal != 24000 || tx.Discount != 2400 || tx.Total != 21600 || tx.PaidAmount != 21600 || tx.ChangeAmount != 0 {
		t.Fatalf("unexpected amounts: %+v", tx)
	}
	if tx.PaymentMethod != models.PaymentMethodQRIS {
		t.Fatalf("expected payment method qris, got %s", tx.PaymentMethod)
	}
	if state.products[1].Stock != 2 {
		t.Fatalf("expected stock 2, got %d", state.products[1].Stock)
	}
}

func TestCheckoutValidationErrors(t *testing.T) {
	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Kopi", Price: 10000, Stock: 2, IsActive: true},
		models.Product{ID: 2, SKU: "SKU-002", Name: "Arsip", Price: 5000, Stock: 10, IsActive: false},
	)
	db := openMemDB(state)
	defer db.Close()
	svc := NewCheckoutService(db)

	tests := []struct {
		name      string
		req       CheckoutRequest
		wantField string
	}{
		{
			name:      "empty items",
			req:       CheckoutRequest{Items: nil},
			wantField: "items",
		},
		{
			name:      "invalid qty and product id",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 0, Qty: -1}}},
			wantField: "items.0.qty",
		},
		{
			name:      "both fixed and percent discount",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 1, Qty: 1}}, Discount: 1000, DiscountPercent: 10},
			wantField: "discount",
		},
		{
			name:      "invalid payment method",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 1, Qty: 1}}, PaymentMethod: "crypto"},
			wantField: "payment_method",
		},
		{
			name:      "product not found",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 99, Qty: 1}}},
			wantField: "items.0.product_id",
		},
		{
			name:      "inactive product",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 2, Qty: 1}}},
			wantField: "items.0.product_id",
		},
		{
			name: "insufficient stock combined duplicates",
			req: CheckoutRequest{Items: []CheckoutItemInput{
				{ProductID: 1, Qty: 2},
				{ProductID: 1, Qty: 1},
			}},
			wantField: "items.0.qty",
		},
		{
			name:      "discount exceeds subtotal",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 1, Qty: 1}}, Discount: 15000},
			wantField: "discount",
		},
		{
			name:      "paid amount less than total",
			req:       CheckoutRequest{Items: []CheckoutItemInput{{ProductID: 1, Qty: 1}}, PaidAmount: int64Ptr(5000)},
			wantField: "paid_amount",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Checkout(context.Background(), tc.req)
			var valErr *ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("expected *ValidationError, got %T (%v)", err, err)
			}
			if _, ok := valErr.Errors[tc.wantField]; !ok {
				t.Fatalf("expected field error %q, got %v", tc.wantField, valErr.Errors)
			}
		})
	}

	// Pastikan stok tidak berubah pada semua kegagalan validasi.
	if state.products[1].Stock != 2 || len(state.transactions) != 0 {
		t.Fatalf("state mutated on failed validation: stock=%d tx=%d", state.products[1].Stock, len(state.transactions))
	}
}

func TestCheckoutRollbackOnInsertItemFailure(t *testing.T) {
	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Kopi", Price: 10000, Stock: 5, IsActive: true},
	)
	state.failInsertItem = true
	db := openMemDB(state)
	defer db.Close()

	svc := NewCheckoutService(db)
	_, err := svc.Checkout(context.Background(), CheckoutRequest{
		Items: []CheckoutItemInput{{ProductID: 1, Qty: 2}},
	})
	if err == nil {
		t.Fatal("expected error when inserting transaction_item fails")
	}
	if state.products[1].Stock != 5 {
		t.Fatalf("expected stock rolled back to 5, got %d", state.products[1].Stock)
	}
	if len(state.transactions) != 0 || len(state.transactionItems) != 0 {
		t.Fatalf("expected 0 persisted rows after rollback, got tx=%d items=%d", len(state.transactions), len(state.transactionItems))
	}
	if state.commitCount != 0 || state.rollbackCount != 1 {
		t.Fatalf("expected 0 commit and 1 rollback, got commit=%d rollback=%d", state.commitCount, state.rollbackCount)
	}
}

func TestCheckoutIdempotencyReturnsExistingTransaction(t *testing.T) {
	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Kopi Hitam", Price: 15000, Stock: 5, IsActive: true},
	)
	db := openMemDB(state)
	defer db.Close()

	svc := NewCheckoutService(db, SQLiteOptions())
	req := CheckoutRequest{
		Items:          []CheckoutItemInput{{ProductID: 1, Qty: 2}},
		IdempotencyKey: "req-abc-123",
		PaymentMethod:  models.PaymentMethodCash,
	}

	first, err := svc.Checkout(context.Background(), req)
	if err != nil {
		t.Fatalf("first checkout failed: %v", err)
	}
	second, err := svc.Checkout(context.Background(), req)
	if err != nil {
		t.Fatalf("second idempotent checkout failed: %v", err)
	}

	if first.ID != second.ID || first.InvoiceNumber != second.InvoiceNumber {
		t.Fatalf("expected same transaction on retry: first=%+v second=%+v", first, second)
	}
	if len(second.Items) != 1 || second.Items[0].Qty != 2 {
		t.Fatalf("expected existing items loaded on idempotent retry, got %+v", second.Items)
	}
	if state.products[1].Stock != 3 {
		t.Fatalf("expected stock deducted only once (3 remaining), got %d", state.products[1].Stock)
	}
	if len(state.transactions) != 1 {
		t.Fatalf("expected only 1 persisted transaction, got %d", len(state.transactions))
	}
}

func TestCheckoutSQLiteAndPostgresPresets(t *testing.T) {
	sqliteOpts := SQLiteOptions()
	if sqliteOpts.Placeholder != PlaceholderQuestion || sqliteOpts.UseForUpdate || sqliteOpts.UseReturningID {
		t.Fatalf("unexpected SQLiteOptions: %+v", sqliteOpts)
	}

	pgOpts := PostgresOptions()
	if pgOpts.Placeholder != PlaceholderDollar || !pgOpts.UseForUpdate || !pgOpts.UseReturningID {
		t.Fatalf("unexpected PostgresOptions: %+v", pgOpts)
	}

	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Teh", Price: 8000, Stock: 10, IsActive: true},
	)
	db := openMemDB(state)
	defer db.Close()

	svc := NewCheckoutService(db, pgOpts)
	tx, err := svc.Checkout(context.Background(), CheckoutRequest{
		Items:          []CheckoutItemInput{{ProductID: 1, Qty: 1}},
		IdempotencyKey: "pg-preset-1",
	})
	if err != nil {
		t.Fatalf("postgres preset checkout failed: %v", err)
	}
	if tx.Total != 8000 || tx.IdempotencyKey != "pg-preset-1" {
		t.Fatalf("unexpected transaction result: %+v", tx)
	}
}

func TestCheckoutIdempotencyKeyValidation(t *testing.T) {
	state := newMemState(
		models.Product{ID: 1, SKU: "SKU-001", Name: "Kopi", Price: 10000, Stock: 5, IsActive: true},
	)
	db := openMemDB(state)
	defer db.Close()

	svc := NewCheckoutService(db, SQLiteOptions())
	_, err := svc.Checkout(context.Background(), CheckoutRequest{
		Items:          []CheckoutItemInput{{ProductID: 1, Qty: 1}},
		IdempotencyKey: strings.Repeat("a", maxIdempotencyKeyLength+1),
	})
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected *ValidationError, got %T (%v)", err, err)
	}
	if _, ok := valErr.Errors["idempotency_key"]; !ok {
		t.Fatalf("expected idempotency_key validation error, got %v", valErr.Errors)
	}
}
