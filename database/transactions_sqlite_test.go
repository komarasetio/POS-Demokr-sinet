package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"pos/models"
	"pos/services"
)

func TestSQLiteTransactionHistoryAndSnapshot(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "pos_history.sqlite")
	db, err := OpenAndMigrateSQLite(ctx, dbPath, filepath.Join("migrations", "sqlite"))
	if err != nil {
		t.Fatalf("OpenAndMigrateSQLite failed: %v", err)
	}
	defer db.Close()

	prodSvc := services.NewProductService(db, services.SQLiteProductOptions())
	checkoutSvc := services.NewCheckoutService(db, services.SQLiteOptions())
	txSvc := services.NewTransactionService(db, services.SQLiteTransactionOptions())

	prods, err := prodSvc.List(ctx, services.ProductFilter{Search: "MNM-001"})
	if err != nil || len(prods) != 1 {
		t.Fatalf("expected Kopi Hitam, got %+v (err=%v)", prods, err)
	}
	kopi := prods[0]

	createdTx, err := checkoutSvc.Checkout(ctx, services.CheckoutRequest{
		Items:         []services.CheckoutItemInput{{ProductID: kopi.ID, Qty: 2}},
		Discount:      3000,
		PaidAmount:    int64Ptr(30000),
		PaymentMethod: models.PaymentMethodQRIS,
		Notes:         "Struk uji",
	})
	if err != nil {
		t.Fatalf("checkout failed: %v", err)
	}

	// Ubah harga produk setelah transaksi -> snapshot transaksi lama tidak boleh ikut berubah.
	_, err = prodSvc.Update(ctx, kopi.ID, services.ProductInput{
		CategoryID: kopi.CategoryID,
		SKU:        kopi.SKU,
		Barcode:    kopi.Barcode,
		Name:       "Kopi Hitam Premium",
		Price:      int64Ptr(25000),
		Stock:      int64Ptr(kopi.Stock - 2),
	})
	if err != nil {
		t.Fatalf("update product failed: %v", err)
	}

	today := time.Now().In(time.Local).Format("2006-01-02")
	list, err := txSvc.List(ctx, services.TransactionFilter{
		Search:    createdTx.InvoiceNumber,
		StartDate: today,
		EndDate:   today,
	})
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 transaction in filtered list, got %d (err=%v)", len(list), err)
	}

	// Filter tanggal masa depan -> harus kosong.
	futureList, err := txSvc.List(ctx, services.TransactionFilter{
		StartDate: "2099-01-01",
		EndDate:   "2099-01-02",
	})
	if err != nil || len(futureList) != 0 {
		t.Fatalf("expected 0 future transactions, got %d (err=%v)", len(futureList), err)
	}

	// Filter tanggal tidak valid -> ValidationError
	_, err = txSvc.List(ctx, services.TransactionFilter{
		StartDate: "2026-12-30",
		EndDate:   "2026-12-01",
	})
	var valErr *services.ValidationError
	if !errors.As(err, &valErr) || valErr.Errors["end_date"] == "" {
		t.Fatalf("expected end_date validation error, got %v", err)
	}

	// GetByID memeriksa snapshot nama & harga lama tetap utuh.
	detail, err := txSvc.GetByID(ctx, createdTx.ID)
	if err != nil {
		t.Fatalf("GetByID failed: %v", err)
	}
	if len(detail.Items) != 1 || detail.Items[0].ProductName != "Kopi Hitam" || detail.Items[0].UnitPrice != 15000 {
		t.Fatalf("snapshot mismatch: %+v", detail.Items)
	}

	// ID tidak ditemukan -> ErrNotFound
	if _, err := txSvc.GetByID(ctx, 99999); !errors.Is(err, services.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
