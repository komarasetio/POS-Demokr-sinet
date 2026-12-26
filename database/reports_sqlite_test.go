package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"pos/models"
	"pos/services"
)

func TestSQLiteSalesReportPeriods(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "pos_report.sqlite")
	db, err := OpenAndMigrateSQLite(ctx, dbPath, filepath.Join("migrations", "sqlite"))
	if err != nil {
		t.Fatalf("OpenAndMigrateSQLite failed: %v", err)
	}
	defer db.Close()

	prodSvc := services.NewProductService(db, services.SQLiteProductOptions())
	checkoutSvc := services.NewCheckoutService(db, services.SQLiteOptions())
	reportSvc := services.NewReportService(db, services.SQLiteReportOptions())

	prods, err := prodSvc.List(ctx, services.ProductFilter{Search: "MNM-001"})
	if err != nil || len(prods) != 1 {
		t.Fatalf("expected seeded product, got %v", err)
	}
	kopi := prods[0]

	_, err = checkoutSvc.Checkout(ctx, services.CheckoutRequest{
		Items:         []services.CheckoutItemInput{{ProductID: kopi.ID, Qty: 2}},
		Discount:      5000,
		PaidAmount:    int64Ptr(30000),
		PaymentMethod: models.PaymentMethodQRIS,
	})
	if err != nil {
		t.Fatalf("checkout failed: %v", err)
	}

	report, err := reportSvc.Generate(ctx, services.ReportFilter{Period: services.ReportPeriodYearly})
	if err != nil {
		t.Fatalf("Generate yearly report failed: %v", err)
	}
	if report.TotalTransactions != 1 || report.TotalRevenue != 25000 || report.TotalDiscount != 5000 {
		t.Fatalf("unexpected report totals: %+v", report)
	}
	if len(report.ByPaymentMethod) != 1 || report.ByPaymentMethod[0].PaymentMethod != models.PaymentMethodQRIS {
		t.Fatalf("unexpected payment breakdown: %+v", report.ByPaymentMethod)
	}
	if len(report.TopProducts) != 1 || report.TopProducts[0].QtySold != 2 {
		t.Fatalf("unexpected top products: %+v", report.TopProducts)
	}

	_, err = reportSvc.Generate(ctx, services.ReportFilter{Period: "invalid"})
	var valErr *services.ValidationError
	if !errors.As(err, &valErr) || valErr.Errors["period"] == "" {
		t.Fatalf("expected period validation error, got %v", err)
	}
}
