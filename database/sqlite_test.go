package database

import (
	"context"
	"path/filepath"
	"testing"

	"pos/services"
)

func TestOpenAndMigrateSQLiteEndToEnd(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	migrationsDir := filepath.Join("migrations", "sqlite")

	db, err := OpenAndMigrateSQLite(ctx, dbPath, migrationsDir)
	if err != nil {
		t.Fatalf("OpenAndMigrateSQLite failed: %v", err)
	}
	defer db.Close()

	// Jalankan ulang untuk memastikan migrasi & seeder idempoten.
	if err := runSQLiteMigrations(ctx, db, migrationsDir); err != nil {
		t.Fatalf("second migration run failed: %v", err)
	}

	catSvc := services.NewCategoryService(db, services.SQLiteCategoryOptions())
	cats, err := catSvc.List(ctx, services.CategoryFilter{})
	if err != nil {
		t.Fatalf("list categories failed: %v", err)
	}
	if len(cats) != 3 {
		t.Fatalf("expected 3 seeded categories, got %d", len(cats))
	}

	prodSvc := services.NewProductService(db, services.SQLiteProductOptions())
	prods, err := prodSvc.List(ctx, services.ProductFilter{Search: "MNM-001"})
	if err != nil {
		t.Fatalf("list products failed: %v", err)
	}
	if len(prods) != 1 || prods[0].Category == nil {
		t.Fatalf("expected 1 seeded product with category, got %+v", prods)
	}
}
