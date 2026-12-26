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

type stubCategoryStore struct {
	listFn   func(ctx context.Context, filter services.CategoryFilter) ([]models.Category, error)
	createFn func(ctx context.Context, input services.CategoryInput) (*models.Category, error)
	updateFn func(ctx context.Context, id int64, input services.CategoryInput) (*models.Category, error)
	deleteFn func(ctx context.Context, id int64) error
}

func (s *stubCategoryStore) List(ctx context.Context, filter services.CategoryFilter) ([]models.Category, error) {
	return s.listFn(ctx, filter)
}
func (s *stubCategoryStore) Create(ctx context.Context, input services.CategoryInput) (*models.Category, error) {
	return s.createFn(ctx, input)
}
func (s *stubCategoryStore) Update(ctx context.Context, id int64, input services.CategoryInput) (*models.Category, error) {
	return s.updateFn(ctx, id, input)
}
func (s *stubCategoryStore) Delete(ctx context.Context, id int64) error {
	return s.deleteFn(ctx, id)
}

type stubProductStore struct {
	listFn   func(ctx context.Context, filter services.ProductFilter) ([]models.Product, error)
	createFn func(ctx context.Context, input services.ProductInput) (*models.Product, error)
	updateFn func(ctx context.Context, id int64, input services.ProductInput) (*models.Product, error)
	deleteFn func(ctx context.Context, id int64) error
}

func (s *stubProductStore) List(ctx context.Context, filter services.ProductFilter) ([]models.Product, error) {
	return s.listFn(ctx, filter)
}
func (s *stubProductStore) Create(ctx context.Context, input services.ProductInput) (*models.Product, error) {
	return s.createFn(ctx, input)
}
func (s *stubProductStore) Update(ctx context.Context, id int64, input services.ProductInput) (*models.Product, error) {
	return s.updateFn(ctx, id, input)
}
func (s *stubProductStore) Delete(ctx context.Context, id int64) error {
	return s.deleteFn(ctx, id)
}

func TestCatalogCategoryRoutes(t *testing.T) {
	catStub := &stubCategoryStore{
		listFn: func(_ context.Context, filter services.CategoryFilter) ([]models.Category, error) {
			if filter.Search != "minum" {
				t.Fatalf("unexpected search filter: %q", filter.Search)
			}
			return []models.Category{{ID: 1, Name: "Minuman", Slug: "minuman", IsActive: true}}, nil
		},
		createFn: func(_ context.Context, input services.CategoryInput) (*models.Category, error) {
			if input.Name == "" {
				return nil, services.NewValidationError("Data kategori tidak valid.", map[string]string{
					"name": "Nama kategori wajib diisi.",
				})
			}
			return &models.Category{ID: 2, Name: input.Name, Slug: "snack", IsActive: true}, nil
		},
		updateFn: func(_ context.Context, id int64, _ services.CategoryInput) (*models.Category, error) {
			if id == 999 {
				return nil, services.ErrNotFound
			}
			return &models.Category{ID: id, Name: "Snack Baru", Slug: "snack-baru", IsActive: true}, nil
		},
		deleteFn: func(_ context.Context, id int64) error {
			if id == 1 {
				return services.NewValidationError("Kategori tidak dapat dihapus.", map[string]string{
					"category": "Masih digunakan produk.",
				})
			}
			return nil
		},
	}

	mux := http.NewServeMux()
	routes.RegisterCatalogRoutes(mux, handlers.NewCategoryHandler(catStub), handlers.NewProductHandler(&stubProductStore{}, catStub))

	// GET Inertia payload
	req := httptest.NewRequest(http.MethodGet, "/categories?search=minum", nil)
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
	if page.Component != "Categories/Index" {
		t.Fatalf("expected Categories/Index, got %q", page.Component)
	}

	// POST 422 validation
	reqPost := httptest.NewRequest(http.MethodPost, "/categories", bytes.NewBufferString(`{"name":""}`))
	reqPost.Header.Set("X-Inertia", "true")
	recPost := httptest.NewRecorder()
	mux.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", recPost.Code)
	}

	// PUT 404
	reqPut := httptest.NewRequest(http.MethodPut, "/categories/999", bytes.NewBufferString(`{"name":"X"}`))
	recPut := httptest.NewRecorder()
	mux.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recPut.Code)
	}

	// PUT 400 invalid id
	reqBadID := httptest.NewRequest(http.MethodPut, "/categories/abc", bytes.NewBufferString(`{"name":"X"}`))
	recBadID := httptest.NewRecorder()
	mux.ServeHTTP(recBadID, reqBadID)
	if recBadID.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recBadID.Code)
	}

	// DELETE 422 FK restriction
	reqDel := httptest.NewRequest(http.MethodDelete, "/categories/1", nil)
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", recDel.Code)
	}
}

func TestCatalogProductRoutes(t *testing.T) {
	catStub := &stubCategoryStore{
		listFn: func(context.Context, services.CategoryFilter) ([]models.Category, error) {
			return []models.Category{{ID: 1, Name: "Minuman", Slug: "minuman", IsActive: true}}, nil
		},
	}
	prodStub := &stubProductStore{
		listFn: func(_ context.Context, filter services.ProductFilter) ([]models.Product, error) {
			if filter.Search != "MNM" {
				t.Fatalf("unexpected search: %q", filter.Search)
			}
			return []models.Product{{ID: 1, SKU: "MNM-001", Name: "Kopi", Price: 15000, Stock: 10, IsActive: true}}, nil
		},
		createFn: func(_ context.Context, input services.ProductInput) (*models.Product, error) {
			if input.Price != nil && *input.Price < 0 {
				return nil, services.NewValidationError("Data produk tidak valid.", map[string]string{
					"price": "Harga jual tidak boleh negatif.",
				})
			}
			return &models.Product{ID: 2, SKU: input.SKU, Name: input.Name, Price: *input.Price, Stock: *input.Stock, IsActive: true}, nil
		},
		updateFn: func(_ context.Context, id int64, _ services.ProductInput) (*models.Product, error) {
			return &models.Product{ID: id, SKU: "MNM-001", Name: "Kopi Baru", Price: 18000, Stock: 12, IsActive: true}, nil
		},
		deleteFn: func(context.Context, int64) error {
			return errors.New("secret sql error")
		},
	}

	mux := http.NewServeMux()
	routes.RegisterCatalogRoutes(mux, handlers.NewCategoryHandler(catStub), handlers.NewProductHandler(prodStub, catStub))

	// GET Inertia payload
	req := httptest.NewRequest(http.MethodGet, "/products?search=MNM", nil)
	req.Header.Set("X-Inertia", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var page handlers.InertiaPagePayload
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("invalid inertia payload: %v", err)
	}
	if page.Component != "Products/Index" {
		t.Fatalf("expected Products/Index, got %q", page.Component)
	}

	// POST success
	reqCreate := httptest.NewRequest(http.MethodPost, "/products", bytes.NewBufferString(`{"sku":"MNM-002","name":"Teh","price":8000,"stock":5}`))
	recCreate := httptest.NewRecorder()
	mux.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", recCreate.Code, recCreate.Body.String())
	}

	// POST negative price -> 422
	reqNeg := httptest.NewRequest(http.MethodPost, "/products", bytes.NewBufferString(`{"sku":"MNM-003","name":"Teh","price":-100,"stock":5}`))
	recNeg := httptest.NewRecorder()
	mux.ServeHTTP(recNeg, reqNeg)
	if recNeg.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", recNeg.Code)
	}

	// DELETE unexpected error masked on 500
	reqDel := httptest.NewRequest(http.MethodDelete, "/products/2", nil)
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", recDel.Code)
	}
	if bytes.Contains(recDel.Body.Bytes(), []byte("secret sql error")) {
		t.Fatalf("internal sql error leaked: %s", recDel.Body.String())
	}
}
