package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"pos/models"
	"pos/services"
)

// ProductStore mendefinisikan kontrak service produk untuk ProductHandler.
type ProductStore interface {
	List(ctx context.Context, filter services.ProductFilter) ([]models.Product, error)
	Create(ctx context.Context, input services.ProductInput) (*models.Product, error)
	Update(ctx context.Context, id int64, input services.ProductInput) (*models.Product, error)
	Delete(ctx context.Context, id int64) error
}

// ProductCategoryLister memuat daftar kategori untuk dropdown filter dan form produk.
type ProductCategoryLister interface {
	List(ctx context.Context, filter services.CategoryFilter) ([]models.Category, error)
}

// ProductHandler menangani endpoint CRUD produk.
type ProductHandler struct {
	service    ProductStore
	categories ProductCategoryLister
	opts       CatalogHandlerOptions
}

// NewProductHandler membuat instance ProductHandler baru.
func NewProductHandler(service ProductStore, categories ProductCategoryLister, opts ...CatalogHandlerOptions) *ProductHandler {
	var cfg CatalogHandlerOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	return &ProductHandler{
		service:    service,
		categories: categories,
		opts:       cfg,
	}
}

// Index menangani GET /products (pencarian nama/SKU/barcode serta filter kategori & status aktif).
func (h *ProductHandler) Index(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	rawCategoryID := strings.TrimSpace(r.URL.Query().Get("category_id"))
	rawActive := strings.TrimSpace(r.URL.Query().Get("is_active"))

	categoryID, err := parseOptionalInt64Query(rawCategoryID, "category_id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
		return
	}
	isActive, err := parseOptionalBoolQuery(rawActive)
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
		return
	}

	if h.service == nil {
		h.logError(errors.New("product service nil pada ProductHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan produk belum tersedia.", nil)
		return
	}

	products, err := h.service.List(r.Context(), services.ProductFilter{
		Search:     search,
		CategoryID: categoryID,
		IsActive:   isActive,
	})
	if err != nil {
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat daftar produk.", nil)
		return
	}

	categories := make([]models.Category, 0)
	if h.categories != nil {
		cats, catErr := h.categories.List(r.Context(), services.CategoryFilter{})
		if catErr != nil {
			h.logError(catErr)
			writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat daftar kategori.", nil)
			return
		}
		categories = cats
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "Products/Index", map[string]any{
		"products":   products,
		"categories": categories,
		"filters": map[string]string{
			"search":      search,
			"category_id": rawCategoryID,
			"is_active":   rawActive,
		},
	}, h.opts.RenderHTML)
}

// Store menangani POST /products.
func (h *ProductHandler) Store(w http.ResponseWriter, r *http.Request) {
	var input services.ProductInput
	if err := decodeStrictJSON(w, r, &input); err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			h.respondValidationError(w, r, valErr.Message, valErr.Errors)
			return
		}
		h.respondValidationError(w, r, "Format request produk tidak valid.", map[string]string{"body": "Body JSON tidak valid."})
		return
	}

	if h.service == nil {
		h.logError(errors.New("product service nil pada ProductHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan produk belum tersedia.", nil)
		return
	}

	product, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.handleServiceError(w, r, err, "Gagal menyimpan produk baru.")
		return
	}

	if isInertiaHeader(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, "Produk berhasil ditambahkan.") {
		return
	}
	writeJSONResponse(w, r, http.StatusCreated, map[string]any{
		"message": "Produk berhasil ditambahkan.",
		"product": product,
		"errors":  map[string]string{},
	})
}

// Update menangani PUT /products/{id}.
func (h *ProductHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusBadRequest, valErr.Message, valErr.Errors)
		return
	}

	var input services.ProductInput
	if err := decodeStrictJSON(w, r, &input); err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			h.respondValidationError(w, r, valErr.Message, valErr.Errors)
			return
		}
		h.respondValidationError(w, r, "Format request produk tidak valid.", map[string]string{"body": "Body JSON tidak valid."})
		return
	}

	if h.service == nil {
		h.logError(errors.New("product service nil pada ProductHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan produk belum tersedia.", nil)
		return
	}

	product, err := h.service.Update(r.Context(), id, input)
	if err != nil {
		h.handleServiceError(w, r, err, "Gagal memperbarui produk.")
		return
	}

	if isInertiaHeader(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, "Produk berhasil diperbarui.") {
		return
	}
	writeJSONResponse(w, r, http.StatusOK, map[string]any{
		"message": "Produk berhasil diperbarui.",
		"product": product,
		"errors":  map[string]string{},
	})
}

// Destroy menangani DELETE /products/{id}.
func (h *ProductHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusBadRequest, valErr.Message, valErr.Errors)
		return
	}

	if h.service == nil {
		h.logError(errors.New("product service nil pada ProductHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan produk belum tersedia.", nil)
		return
	}

	if err := h.service.Delete(r.Context(), id); err != nil {
		h.handleServiceError(w, r, err, "Gagal menghapus produk.")
		return
	}

	if isInertiaHeader(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, "Produk berhasil dihapus.") {
		return
	}
	writeJSONResponse(w, r, http.StatusOK, map[string]any{
		"message": "Produk berhasil dihapus.",
		"errors":  map[string]string{},
	})
}

func (h *ProductHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error, fallbackMsg string) {
	var valErr *services.ValidationError
	if errors.As(err, &valErr) {
		h.respondValidationError(w, r, valErr.Message, valErr.Errors)
		return
	}
	if errors.Is(err, services.ErrNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "Produk tidak ditemukan.", nil)
		return
	}
	h.logError(err)
	writeAPIError(w, r, http.StatusInternalServerError, fallbackMsg, nil)
}

func (h *ProductHandler) respondValidationError(w http.ResponseWriter, r *http.Request, message string, fieldErrors map[string]string) {
	if isInertiaHeader(r) && h.opts.OnValidationFlash != nil && h.opts.OnValidationFlash(w, r, message, fieldErrors) {
		return
	}
	writeAPIError(w, r, http.StatusUnprocessableEntity, message, fieldErrors)
}

func (h *ProductHandler) logError(err error) {
	if h.opts.LogError != nil {
		h.opts.LogError(err)
	}
}
