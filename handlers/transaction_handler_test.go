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

type stubTransactionStore struct {
	listFn  func(ctx context.Context, filter services.TransactionFilter) ([]models.Transaction, error)
	getByID func(ctx context.Context, id int64) (*models.Transaction, error)
}

func (s *stubTransactionStore) List(ctx context.Context, filter services.TransactionFilter) ([]models.Transaction, error) {
	return s.listFn(ctx, filter)
}
func (s *stubTransactionStore) GetByID(ctx context.Context, id int64) (*models.Transaction, error) {
	return s.getByID(ctx, id)
}

func TestTransactionRoutesInertiaAndJSON(t *testing.T) {
	stub := &stubTransactionStore{
		listFn: func(_ context.Context, filter services.TransactionFilter) ([]models.Transaction, error) {
			if filter.StartDate == "invalid" {
				return nil, services.NewValidationError("Filter tanggal tidak valid.", map[string]string{
					"start_date": "Format tanggal mulai harus YYYY-MM-DD.",
				})
			}
			return []models.Transaction{
				{ID: 1, InvoiceNumber: "INV-20261226-AAA", Total: 25000, PaidAmount: 30000, ChangeAmount: 5000, PaymentMethod: "cash"},
			}, nil
		},
		getByID: func(_ context.Context, id int64) (*models.Transaction, error) {
			if id == 404 {
				return nil, services.ErrNotFound
			}
			if id == 500 {
				return nil, errors.New("pq: secret db details")
			}
			return &models.Transaction{
				ID:            id,
				InvoiceNumber: "INV-20261226-AAA",
				Subtotal:      30000,
				Discount:      5000,
				Total:         25000,
				PaidAmount:    30000,
				ChangeAmount:  5000,
				PaymentMethod: "cash",
				Items: []models.TransactionItem{
					{ID: 1, TransactionID: id, ProductID: 1, ProductName: "Kopi Hitam", UnitPrice: 15000, Qty: 2, Subtotal: 30000},
				},
			}, nil
		},
	}

	mux := http.NewServeMux()
	routes.RegisterTransactionRoutes(mux, handlers.NewTransactionHandler(stub, handlers.TransactionHandlerOptions{
		StoreName:   "Kedai Kopi",
		CashierName: "Budi",
	}))

	// GET /transactions (Inertia)
	reqList := httptest.NewRequest(http.MethodGet, "/transactions?search=INV", nil)
	reqList.Header.Set("X-Inertia", "true")
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recList.Code, recList.Body.String())
	}
	var page handlers.InertiaPagePayload
	if err := json.Unmarshal(recList.Body.Bytes(), &page); err != nil {
		t.Fatalf("invalid inertia payload: %v", err)
	}
	if page.Component != "Transactions/Index" {
		t.Fatalf("expected Transactions/Index, got %q", page.Component)
	}

	// GET /transactions invalid filter -> 422
	reqBadFilter := httptest.NewRequest(http.MethodGet, "/transactions?start_date=invalid", nil)
	recBadFilter := httptest.NewRecorder()
	mux.ServeHTTP(recBadFilter, reqBadFilter)
	if recBadFilter.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", recBadFilter.Code)
	}

	// GET /transactions/{id} JSON detail
	reqShow := httptest.NewRequest(http.MethodGet, "/transactions/1", nil)
	reqShow.Header.Set("Accept", "application/json")
	recShow := httptest.NewRecorder()
	mux.ServeHTTP(recShow, reqShow)
	if recShow.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", recShow.Code)
	}
	if !bytes.Contains(recShow.Body.Bytes(), []byte("Kopi Hitam")) {
		t.Fatalf("expected item snapshot in detail response: %s", recShow.Body.String())
	}

	// GET /transactions/{id} 404 & 400 & masked 500
	for _, tc := range []struct {
		url  string
		code int
	}{
		{"/transactions/404", http.StatusNotFound},
		{"/transactions/abc", http.StatusBadRequest},
		{"/transactions/500", http.StatusInternalServerError},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Fatalf("%s expected %d, got %d", tc.url, tc.code, rec.Code)
		}
		if bytes.Contains(rec.Body.Bytes(), []byte("secret db details")) {
			t.Fatalf("internal db error leaked on %s", tc.url)
		}
	}
}
