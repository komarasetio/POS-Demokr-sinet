package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"pos/handlers"
	"pos/models"
	"pos/routes"
	"pos/services"
)

type stubCheckoutService struct {
	fn func(ctx context.Context, req services.CheckoutRequest) (*models.Transaction, error)
}

func (s *stubCheckoutService) Checkout(ctx context.Context, req services.CheckoutRequest) (*models.Transaction, error) {
	return s.fn(ctx, req)
}

func TestPOSIndexRouteInertia(t *testing.T) {
	mux := http.NewServeMux()
	prodStub := &stubProductStore{
		listFn: func(_ context.Context, filter services.ProductFilter) ([]models.Product, error) {
			if filter.IsActive == nil || !*filter.IsActive {
				t.Fatal("expected GET /pos to filter active products only")
			}
			return []models.Product{{ID: 1, SKU: "MNM-001", Name: "Kopi Hitam", Price: 15000, Stock: 10, IsActive: true}}, nil
		},
	}
	catStub := &stubCategoryStore{
		listFn: func(_ context.Context, filter services.CategoryFilter) ([]models.Category, error) {
			if filter.IsActive == nil || !*filter.IsActive {
				t.Fatal("expected GET /pos to filter active categories only")
			}
			return []models.Category{{ID: 1, Name: "Minuman", Slug: "minuman", IsActive: true}}, nil
		},
	}
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(&stubCheckoutService{}, handlers.POSHandlerOptions{
		Products:   prodStub,
		Categories: catStub,
	}))

	req := httptest.NewRequest(http.MethodGet, "/pos", nil)
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var page handlers.InertiaPagePayload
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("invalid inertia payload: %v", err)
	}
	if page.Component != "POS/Index" {
		t.Fatalf("expected POS/Index, got %q", page.Component)
	}
}

func TestPOSCheckoutRouteSuccessInertia(t *testing.T) {
	mux := http.NewServeMux()
	svc := &stubCheckoutService{
		fn: func(_ context.Context, req services.CheckoutRequest) (*models.Transaction, error) {
			if len(req.Items) != 1 || req.Items[0].ProductID != 1 || req.Items[0].Qty != 2 {
				t.Fatalf("unexpected request forwarded: %+v", req)
			}
			return &models.Transaction{
				ID:            10,
				InvoiceNumber: "INV-20261226-ABCD1234",
				Subtotal:      30000,
				Discount:      5000,
				Total:         25000,
				PaidAmount:    25000,
				ChangeAmount:  0,
				PaymentMethod: models.PaymentMethodCash,
				Status:        models.TransactionStatusCompleted,
			}, nil
		},
	}
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(svc))

	body := `{"items":[{"product_id":1,"qty":2}],"discount":5000,"payment_method":"cash"}`
	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Inertia") != "true" {
		t.Fatalf("expected X-Inertia header echoed")
	}
	if rec.Header().Get("Vary") != "X-Inertia" {
		t.Fatalf("expected Vary: X-Inertia, got %q", rec.Header().Get("Vary"))
	}

	var resp handlers.InertiaCheckoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if resp.Transaction == nil || resp.Transaction.Total != 25000 {
		t.Fatalf("unexpected transaction payload: %+v", resp.Transaction)
	}
}

func TestPOSCheckoutValidationError422(t *testing.T) {
	mux := http.NewServeMux()
	svc := &stubCheckoutService{
		fn: func(context.Context, services.CheckoutRequest) (*models.Transaction, error) {
			return nil, services.NewValidationError("Validasi stok gagal.", map[string]string{
				"items.0.qty": "Stok produk 'Kopi' tidak mencukupi (tersedia: 1, diminta: 3).",
			})
		},
	}
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(svc))

	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewBufferString(`{"items":[{"product_id":1,"qty":3}]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp handlers.InertiaCheckoutResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if resp.Errors["items.0.qty"] == "" {
		t.Fatalf("expected items.0.qty error, got %v", resp.Errors)
	}
}

func TestPOSCheckoutUnknownFieldAndEmptyBody(t *testing.T) {
	mux := http.NewServeMux()
	svc := &stubCheckoutService{
		fn: func(context.Context, services.CheckoutRequest) (*models.Transaction, error) {
			t.Fatal("service should not be called for invalid JSON")
			return nil, nil
		},
	}
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(svc))

	// Unknown field
	req1 := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewBufferString(`{"items":[],"foo":"bar"}`))
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for unknown field, got %d", rec1.Code)
	}

	// Empty body
	req2 := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewBufferString(""))
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for empty body, got %d", rec2.Code)
	}
}

func TestPOSCheckoutInternalErrorMasked(t *testing.T) {
	var logged error
	mux := http.NewServeMux()
	svc := &stubCheckoutService{
		fn: func(context.Context, services.CheckoutRequest) (*models.Transaction, error) {
			return nil, errors.New("pq: secret internal sql detail")
		},
	}
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(svc, handlers.POSHandlerOptions{
		LogError: func(err error) { logged = err },
	}))

	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewBufferString(`{"items":[{"product_id":1,"qty":1}]}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if logged == nil {
		t.Fatal("expected internal error to be logged")
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("secret internal sql detail")) {
		t.Fatalf("internal error leaked to response: %s", rec.Body.String())
	}
}

func TestPOSCheckoutInertiaFlashRedirectHook(t *testing.T) {
	mux := http.NewServeMux()
	svc := &stubCheckoutService{
		fn: func(context.Context, services.CheckoutRequest) (*models.Transaction, error) {
			return nil, services.NewValidationError("Data tidak valid.", map[string]string{
				"items": "Daftar item transaksi tidak boleh kosong.",
			})
		},
	}
	routes.RegisterPOSRoutes(mux, handlers.NewPOSHandler(svc, handlers.POSHandlerOptions{
		OnValidationFlash: func(w http.ResponseWriter, r *http.Request, _ string, fieldErrors map[string]string) bool {
			if fieldErrors["items"] == "" {
				return false
			}
			http.Redirect(w, r, "/pos", http.StatusSeeOther)
			return true
		},
	}))

	req := httptest.NewRequest(http.MethodPost, "/pos/checkout", bytes.NewBufferString(`{"items":[]}`))
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/pos" {
		t.Fatalf("expected 303 redirect to /pos, got %d location=%q", rec.Code, rec.Header().Get("Location"))
	}
}
