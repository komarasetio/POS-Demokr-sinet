package database

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"pos/models"
	"pos/services"
)

func int64Ptr(v int64) *int64 { return &v }

func TestSQLiteAtomicCheckoutAndEdgeCases(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "pos_checkout.sqlite")
	db, err := OpenAndMigrateSQLite(ctx, dbPath, filepath.Join("migrations", "sqlite"))
	if err != nil {
		t.Fatalf("OpenAndMigrateSQLite failed: %v", err)
	}
	defer db.Close()

	prodSvc := services.NewProductService(db, services.SQLiteProductOptions())
	checkoutSvc := services.NewCheckoutService(db, services.SQLiteOptions())

	kopi, err := prodSvc.List(ctx, services.ProductFilter{Search: "MNM-001"})
	if err != nil || len(kopi) != 1 {
		t.Fatalf("expected seeded Kopi Hitam, got %+v (err=%v)", kopi, err)
	}
	initialStock := kopi[0].Stock

	// 1. Skenario sukses dengan diskon & kembalian
	tx, err := checkoutSvc.Checkout(ctx, services.CheckoutRequest{
		Items:          []services.CheckoutItemInput{{ProductID: kopi[0].ID, Qty: 2}},
		Discount:       5000,
		PaidAmount:     int64Ptr(50000),
		PaymentMethod:  models.PaymentMethodCash,
		IdempotencyKey: "sqlite-idem-001",
		Notes:          "Test sukses",
	})
	if err != nil {
		t.Fatalf("checkout sukses gagal: %v", err)
	}
	// 2 * 15000 = 30000 - 5000 = 25000, kembalian = 25000
	if tx.Subtotal != 30000 || tx.Discount != 5000 || tx.Total != 25000 || tx.ChangeAmount != 25000 {
		t.Fatalf("nominal tidak sesuai: %+v", tx)
	}
	if len(tx.Items) != 1 || tx.Items[0].ProductName != "Kopi Hitam" {
		t.Fatalf("snapshot item tidak sesuai: %+v", tx.Items)
	}

	afterSuccess, err := prodSvc.GetByID(ctx, kopi[0].ID)
	if err != nil || afterSuccess.Stock != initialStock-2 {
		t.Fatalf("stok tidak berkurang benar: got %d want %d (err=%v)", afterSuccess.Stock, initialStock-2, err)
	}

	// 2. Retry idempotency_key harus mengembalikan transaksi yang sama tanpa memotong stok ulang
	retryTx, err := checkoutSvc.Checkout(ctx, services.CheckoutRequest{
		Items:          []services.CheckoutItemInput{{ProductID: kopi[0].ID, Qty: 2}},
		Discount:       5000,
		PaidAmount:     int64Ptr(50000),
		PaymentMethod:  models.PaymentMethodCash,
		IdempotencyKey: "sqlite-idem-001",
	})
	if err != nil {
		t.Fatalf("retry idempotent gagal: %v", err)
	}
	if retryTx.ID != tx.ID || retryTx.InvoiceNumber != tx.InvoiceNumber || len(retryTx.Items) != 1 {
		t.Fatalf("retry idempotent tidak mengembalikan transaksi lama: %+v vs %+v", retryTx, tx)
	}
	afterRetry, _ := prodSvc.GetByID(ctx, kopi[0].ID)
	if afterRetry.Stock != initialStock-2 {
		t.Fatalf("stok terpotong ganda saat retry: %d", afterRetry.Stock)
	}

	// 3. Stok kurang -> 422 ValidationError & stok tetap utuh
	_, err = checkoutSvc.Checkout(ctx, services.CheckoutRequest{
		Items:      []services.CheckoutItemInput{{ProductID: kopi[0].ID, Qty: initialStock + 10}},
		PaidAmount: int64Ptr(10000000),
	})
	var valErr *services.ValidationError
	if !errors.As(err, &valErr) || valErr.Errors["items.0.qty"] == "" {
		t.Fatalf("expected items.0.qty validation error, got %v", err)
	}
	afterInsufficient, _ := prodSvc.GetByID(ctx, kopi[0].ID)
	if afterInsufficient.Stock != initialStock-2 {
		t.Fatalf("stok berubah pada checkout gagal: %d", afterInsufficient.Stock)
	}

	// 4. Uang bayar kurang dari total -> 422 ValidationError & stok tetap utuh
	_, err = checkoutSvc.Checkout(ctx, services.CheckoutRequest{
		Items:      []services.CheckoutItemInput{{ProductID: kopi[0].ID, Qty: 1}},
		PaidAmount: int64Ptr(1000),
	})
	if !errors.As(err, &valErr) || valErr.Errors["paid_amount"] == "" {
		t.Fatalf("expected paid_amount validation error, got %v", err)
	}
	afterShortPay, _ := prodSvc.GetByID(ctx, kopi[0].ID)
	if afterShortPay.Stock != initialStock-2 {
		t.Fatalf("stok berubah pada pembayaran kurang: %d", afterShortPay.Stock)
	}

	// 5. Konkurensi: 2 checkout bersamaan pada stok tersisa 1 -> hanya 1 yang sukses
	limited, err := prodSvc.Create(ctx, services.ProductInput{
		SKU:   "LTD-001",
		Name:  "Limited Item",
		Price: int64Ptr(10000),
		Stock: int64Ptr(1),
	})
	if err != nil {
		t.Fatalf("gagal membuat produk stok 1: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = checkoutSvc.Checkout(ctx, services.CheckoutRequest{
				Items:      []services.CheckoutItemInput{{ProductID: limited.ID, Qty: 1}},
				PaidAmount: int64Ptr(10000),
			})
		}(i)
	}
	wg.Wait()

	successCount := 0
	valErrCount := 0
	for _, e := range errs {
		if e == nil {
			successCount++
		} else if errors.As(e, &valErr) {
			valErrCount++
		} else {
			t.Fatalf("unexpected concurrent error: %v", e)
		}
	}
	if successCount != 1 || valErrCount != 1 {
		t.Fatalf("expected 1 success and 1 validation error, got success=%d valErr=%d errs=%v", successCount, valErrCount, errs)
	}
	afterRace, _ := prodSvc.GetByID(ctx, limited.ID)
	if afterRace.Stock != 0 {
		t.Fatalf("expected remaining stock 0, got %d", afterRace.Stock)
	}
}
