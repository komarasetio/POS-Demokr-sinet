package routes

import (
	"net/http"

	"pos/handlers"
)

// RegisterPOSRoutes mendaftarkan route khusus alur kasir (POS).
// Tidak mengubah konfigurasi auth atau route di luar alur POS.
func RegisterPOSRoutes(mux *http.ServeMux, posHandler *handlers.POSHandler) {
	mux.HandleFunc("GET /pos", posHandler.Index)
	mux.HandleFunc("POST /pos/checkout", posHandler.Checkout)
}

// RegisterCatalogRoutes mendaftarkan route CRUD untuk kategori dan produk.
func RegisterCatalogRoutes(
	mux *http.ServeMux,
	categoryHandler *handlers.CategoryHandler,
	productHandler *handlers.ProductHandler,
) {
	mux.HandleFunc("GET /categories", categoryHandler.Index)
	mux.HandleFunc("POST /categories", categoryHandler.Store)
	mux.HandleFunc("PUT /categories/{id}", categoryHandler.Update)
	mux.HandleFunc("DELETE /categories/{id}", categoryHandler.Destroy)

	mux.HandleFunc("GET /products", productHandler.Index)
	mux.HandleFunc("POST /products", productHandler.Store)
	mux.HandleFunc("PUT /products/{id}", productHandler.Update)
	mux.HandleFunc("DELETE /products/{id}", productHandler.Destroy)
}

// RegisterTransactionRoutes mendaftarkan route riwayat dan detail transaksi.
func RegisterTransactionRoutes(mux *http.ServeMux, transactionHandler *handlers.TransactionHandler) {
	mux.HandleFunc("GET /transactions", transactionHandler.Index)
	mux.HandleFunc("GET /transactions/{id}", transactionHandler.Show)
}

// RegisterReportRoutes mendaftarkan route laporan penjualan.
func RegisterReportRoutes(mux *http.ServeMux, reportHandler *handlers.ReportHandler) {
	mux.HandleFunc("GET /reports", reportHandler.Index)
}

// RegisterAuthRoutes mendaftarkan halaman login serta proxy endpoint Better Auth (/api/auth/*).
func RegisterAuthRoutes(mux *http.ServeMux, authHandler *handlers.AuthHandler, authProxy http.Handler) {
	mux.HandleFunc("GET /login", authHandler.LoginPage)
	if authProxy != nil {
		mux.Handle("/api/auth/", authProxy)
	}
}
