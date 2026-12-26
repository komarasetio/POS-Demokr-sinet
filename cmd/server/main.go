package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"pos/database"
	"pos/handlers"
	"pos/routes"
	"pos/services"
)

func main() {
	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = filepath.Join("storage", "pos.sqlite")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	db, err := database.OpenAndMigrateSQLite(ctx, dbPath, filepath.Join("database", "migrations", "sqlite"))
	cancel()
	if err != nil {
		log.Fatalf("gagal menyiapkan database SQLite: %v", err)
	}
	defer func() {
		_ = db.Close()
	}()

	logErr := func(err error) {
		log.Printf("pos server error: %v", err)
	}

	inertiaRenderer := &handlers.InertiaHTMLRenderer{
		ManifestPath: filepath.Join("public", "build", ".vite", "manifest.json"),
		Entry:        "resources/js/app.tsx",
		Title:        "Toko Demokr@sinet — Sistem Kasir",
	}

	storeName := os.Getenv("STORE_NAME")
	if storeName == "" {
		storeName = "Toko Demokr@sinet"
	}
	cashierName := os.Getenv("CASHIER_NAME")
	if cashierName == "" {
		cashierName = "Kasir"
	}

	betterAuthURL := os.Getenv("BETTER_AUTH_INTERNAL_URL")
	if betterAuthURL == "" {
		betterAuthURL = "http://127.0.0.1:8787"
	}
	authVerifier := handlers.NewBetterAuthVerifier(betterAuthURL)
	authHandler := handlers.NewAuthHandler(authVerifier, handlers.AuthHandlerOptions{
		StoreName:  storeName,
		RenderHTML: inertiaRenderer.Render,
		LogError:   logErr,
	})
	authProxy, err := handlers.NewBetterAuthProxy(betterAuthURL, logErr)
	if err != nil {
		log.Fatalf("gagal menyiapkan proxy Better Auth: %v", err)
	}

	categoryService := services.NewCategoryService(db, services.SQLiteCategoryOptions())
	productService := services.NewProductService(db, services.SQLiteProductOptions())

	// Pengembangan lokal memakai SQLite (services.SQLiteOptions()).
	// Saat deploy PostgreSQL, ganti dengan services.PostgresOptions().
	checkoutService := services.NewCheckoutService(db, services.SQLiteOptions())
	posHandler := handlers.NewPOSHandler(checkoutService, handlers.POSHandlerOptions{
		Products:   productService,
		Categories: categoryService,
		RenderHTML: inertiaRenderer.Render,
		LogError:   logErr,
	})

	catalogOpts := handlers.CatalogHandlerOptions{
		RenderHTML: inertiaRenderer.Render,
		LogError:   logErr,
	}
	categoryHandler := handlers.NewCategoryHandler(categoryService, catalogOpts)
	productHandler := handlers.NewProductHandler(productService, categoryService, catalogOpts)

	transactionService := services.NewTransactionService(db, services.SQLiteTransactionOptions())
	transactionHandler := handlers.NewTransactionHandler(transactionService, handlers.TransactionHandlerOptions{
		StoreName:   storeName,
		CashierName: cashierName,
		RenderHTML:  inertiaRenderer.Render,
		LogError:    logErr,
	})

	reportService := services.NewReportService(db, services.SQLiteReportOptions())
	reportHandler := handlers.NewReportHandler(reportService, handlers.ReportHandlerOptions{
		StoreName:  storeName,
		RenderHTML: inertiaRenderer.Render,
		LogError:   logErr,
	})

	// Pisahkan route berdasarkan hak akses role:
	// - admin: semua fitur (kasir, produk, kategori, riwayat, laporan)
	// - input_barang: katalog (produk & kategori)
	// - kasir: transaksi kasir, riwayat transaksi & laporan
	posMux := http.NewServeMux()
	routes.RegisterPOSRoutes(posMux, posHandler)
	routes.RegisterTransactionRoutes(posMux, transactionHandler)
	routes.RegisterReportRoutes(posMux, reportHandler)

	catalogMux := http.NewServeMux()
	routes.RegisterCatalogRoutes(catalogMux, categoryHandler, productHandler)

	mux := http.NewServeMux()
	mux.Handle("/build/", http.StripPrefix("/build/", http.FileServer(http.Dir(filepath.Join("public", "build")))))
	mux.HandleFunc("GET /{$}", authHandler.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
		user := handlers.AuthUserFromContext(r.Context())
		if user == nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		http.Redirect(w, r, handlers.DefaultHomePath(user.Role), http.StatusFound)
	}))
	routes.RegisterAuthRoutes(mux, authHandler, authProxy)

	requirePOS := authHandler.RequireRole(handlers.RoleAdmin, handlers.RoleKasir)
	requireCatalog := authHandler.RequireRole(handlers.RoleAdmin, handlers.RoleInputBarang)

	mux.HandleFunc("/pos", requirePOS(posMux.ServeHTTP))
	mux.HandleFunc("/pos/", requirePOS(posMux.ServeHTTP))
	mux.HandleFunc("/transactions", requirePOS(posMux.ServeHTTP))
	mux.HandleFunc("/transactions/", requirePOS(posMux.ServeHTTP))
	mux.HandleFunc("/reports", requirePOS(posMux.ServeHTTP))
	mux.HandleFunc("/reports/", requirePOS(posMux.ServeHTTP))
	mux.HandleFunc("/products", requireCatalog(catalogMux.ServeHTTP))
	mux.HandleFunc("/products/", requireCatalog(catalogMux.ServeHTTP))
	mux.HandleFunc("/categories", requireCatalog(catalogMux.ServeHTTP))
	mux.HandleFunc("/categories/", requireCatalog(catalogMux.ServeHTTP))

	addr := os.Getenv("POS_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	log.Printf("POS SQLite siap (%s)", dbPath)
	log.Printf("Better Auth proxy -> %s", betterAuthURL)
	log.Printf("Server POS berjalan di http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
