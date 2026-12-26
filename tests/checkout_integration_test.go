package tests

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"pos/database"
	"pos/handlers"
	"pos/models"
	"pos/routes"
	"pos/services"
)

type testApp struct {
	db     *sql.DB
	mux    *http.ServeMux
	prod   *services.ProductService
	txHist *services.TransactionService
}

func setupTestApp(t *testing.T) *testApp {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "pos_e2e.sqlite")
	migrationsDir := filepath.Join("..", "database", "migrations", "sqlite")

	db, err := database.OpenAndMigrateSQLite(ctx, dbPath, migrationsDir)
	if err != nil {
		t.Fatalf("OpenAndMigrateSQLite failed: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	catSvc := services.NewCategoryService(db, services.SQLiteCategoryOptions())
	prodSvc := services.NewProductService(db, services.SQLiteProductOptions())
	checkoutSvc := services.NewCheckoutService(db, services.SQLiteOptions())
	txSvc := services.NewTransactionService(db, services.SQLiteTransactionOptions())

	mux := http.NewServeMux()
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(checkoutSvc, handlers.POSHandlerOptions{
		Products:   prodSvc,
		Categories: catSvc,
	}))
	routes.RegisterCatalogRoutes(
		mux,
		handlers.NewCategoryHandler(catSvc),
		handlers.NewProductHandler(prodSvc, catSvc),
	)
	routes.RegisterTransactionRoutes(mux, handlers.NewTransactionHandler(txSvc))

	return &testApp{
		db:     db,
		mux:    mux,
		prod:   prodSvc,
		txHist: txSvc,
	}
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var count int
	if err := db.QueryRow("SELECT COUNT(1) FROM " + table).Scan(&count); err != nil {
		t.Fatalf("count %s failed: %v", table, err)
	}
	return count
}

func findProductBySKU(t *testing.T, app *testApp, sku string) models.Product {
	t.Helper()
	list, err := app.prod.List(context.Background(), services.ProductFilter{Search: sku})
	if err != nil || len(list) == 0 {
		t.Fatalf("product %s not found: %v", sku, err)
	}
	for _, p := range list {
		if p.SKU == sku {
			return p
		}
	}
	t.Fatalf("exact SKU %s not found", sku)
	return models.Product{}
}

func TestCheckoutValidUpdatesStockAndPersistsTransaction(t *testing.T) {
	app := setupTestApp(t)

	kopi := findProductBySKU(t, app, "MNM-001") // Harga 15000, Stok awal 50
	roti := findProductBySKU(t, app, "MKN-001") // Harga 20000, Stok awal 30

	payload := map[string]any{
		"items": []map[string]any{
			{"product_id": kopi.ID, "qty": 2}, // 30000
			{"product_id": roti.ID, "qty": 1}, // 20000 -> Subtotal 50000
		},
		"discount":        5000,  // Total 45000
		"paid_amount":     50000, // Kembalian 5000
		"payment_method":  "cash",
		"idempotency_key": "e2e-valid-001",
		"notes":           "Uji checkout valid",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()
	app.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected HTTP 201, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp handlers.InertiaCheckoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if resp.Transaction == nil {
		t.Fatal("expected transaction in response")
	}

	tx := resp.Transaction
	if tx.Subtotal != 50000 || tx.Discount != 5000 || tx.Total != 45000 || tx.PaidAmount != 50000 || tx.ChangeAmount != 5000 {
		t.Fatalf("nominal tidak sesuai: subtotal=%d discount=%d total=%d paid=%d change=%d",
			tx.Subtotal, tx.Discount, tx.Total, tx.PaidAmount, tx.ChangeAmount)
	}
	if len(tx.Items) != 2 {
		t.Fatalf("expected 2 transaction items, got %d", len(tx.Items))
	}

	// Pastikan stok produk berkurang di database.
	kopiAfter := findProductBySKU(t, app, "MNM-001")
	rotiAfter := findProductBySKU(t, app, "MKN-001")
	if kopiAfter.Stock != kopi.Stock-2 {
		t.Fatalf("expected kopi stock %d, got %d", kopi.Stock-2, kopiAfter.Stock)
	}
	if rotiAfter.Stock != roti.Stock-1 {
		t.Fatalf("expected roti stock %d, got %d", roti.Stock-1, rotiAfter.Stock)
	}

	// Pastikan transaksi dan item tersimpan di tabel transactions & transaction_items.
	if got := countRows(t, app.db, "transactions"); got != 1 {
		t.Fatalf("expected 1 row in transactions, got %d", got)
	}
	if got := countRows(t, app.db, "transaction_items"); got != 2 {
		t.Fatalf("expected 2 rows in transaction_items, got %d", got)
	}

	// Pastikan bisa dibaca kembali dari riwayat transaksi lengkap dengan snapshot item.
	persisted, err := app.txHist.GetByID(context.Background(), tx.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if persisted.InvoiceNumber != tx.InvoiceNumber || len(persisted.Items) != 2 {
		t.Fatalf("unexpected persisted transaction: %+v", persisted)
	}
}

func TestCheckoutQtyExceedsStockRejectedWithoutMutatingDB(t *testing.T) {
	app := setupTestApp(t)

	kopi := findProductBySKU(t, app, "MNM-001")
	roti := findProductBySKU(t, app, "MKN-001")

	payload := map[string]any{
		"items": []map[string]any{
			{"product_id": roti.ID, "qty": 1},              // valid
			{"product_id": kopi.ID, "qty": kopi.Stock + 5}, // melebihi stok
		},
		"paid_amount":    5000000,
		"payment_method": "cash",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()
	app.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected HTTP 422, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp handlers.InertiaCheckoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if resp.Errors["items.1.qty"] == "" {
		t.Fatalf("expected error on items.1.qty, got %v", resp.Errors)
	}

	// Stok kedua produk tidak boleh berubah sama sekali.
	if after := findProductBySKU(t, app, "MNM-001").Stock; after != kopi.Stock {
		t.Fatalf("kopi stock mutated: got %d want %d", after, kopi.Stock)
	}
	if after := findProductBySKU(t, app, "MKN-001").Stock; after != roti.Stock {
		t.Fatalf("roti stock mutated: got %d want %d", after, roti.Stock)
	}

	// Tidak ada record transaksi atau item baru yang tersimpan.
	if got := countRows(t, app.db, "transactions"); got != 0 {
		t.Fatalf("expected 0 rows in transactions, got %d", got)
	}
	if got := countRows(t, app.db, "transaction_items"); got != 0 {
		t.Fatalf("expected 0 rows in transaction_items, got %d", got)
	}
}

func TestCheckoutPaidAmountLessThanTotalRejected(t *testing.T) {
	app := setupTestApp(t)

	kopi := findProductBySKU(t, app, "MNM-001") // Harga 15000

	payload := map[string]any{
		"items": []map[string]any{
			{"product_id": kopi.ID, "qty": 2}, // Total 30000
		},
		"paid_amount":    20000, // Kurang dari 30000
		"payment_method": "cash",
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()
	app.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected HTTP 422, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp handlers.InertiaCheckoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if resp.Errors["paid_amount"] == "" {
		t.Fatalf("expected error on paid_amount, got %v", resp.Errors)
	}

	if after := findProductBySKU(t, app, "MNM-001").Stock; after != kopi.Stock {
		t.Fatalf("stock mutated on underpayment: got %d want %d", after, kopi.Stock)
	}
	if got := countRows(t, app.db, "transactions"); got != 0 {
		t.Fatalf("expected 0 rows in transactions, got %d", got)
	}
}
