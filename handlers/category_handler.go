package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"pos/models"
	"pos/services"
)

// CategoryStore mendefinisikan kontrak service kategori untuk CategoryHandler.
type CategoryStore interface {
	List(ctx context.Context, filter services.CategoryFilter) ([]models.Category, error)
	Create(ctx context.Context, input services.CategoryInput) (*models.Category, error)
	Update(ctx context.Context, id int64, input services.CategoryInput) (*models.Category, error)
	Delete(ctx context.Context, id int64) error
}

// CatalogHandlerOptions menyediakan hook opsional untuk logging, HTML shell Inertia, dan flash redirect Inertia.
type CatalogHandlerOptions struct {
	OnValidationFlash func(w http.ResponseWriter, r *http.Request, message string, fieldErrors map[string]string) bool
	OnSuccessFlash    func(w http.ResponseWriter, r *http.Request, message string) bool
	RenderHTML        func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error
	LogError          func(err error)
}

// CategoryHandler menangani endpoint CRUD kategori produk.
type CategoryHandler struct {
	service CategoryStore
	opts    CatalogHandlerOptions
}

// NewCategoryHandler membuat instance CategoryHandler baru.
func NewCategoryHandler(service CategoryStore, opts ...CatalogHandlerOptions) *CategoryHandler {
	var cfg CatalogHandlerOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	return &CategoryHandler{service: service, opts: cfg}
}

// Index menangani GET /categories (pencarian nama/slug & filter status aktif).
func (h *CategoryHandler) Index(w http.ResponseWriter, r *http.Request) {
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	rawActive := strings.TrimSpace(r.URL.Query().Get("is_active"))

	isActive, err := parseOptionalBoolQuery(rawActive)
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
		return
	}

	if h.service == nil {
		h.logError(errors.New("category service nil pada CategoryHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan kategori belum tersedia.", nil)
		return
	}

	categories, err := h.service.List(r.Context(), services.CategoryFilter{
		Search:   search,
		IsActive: isActive,
	})
	if err != nil {
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat daftar kategori.", nil)
		return
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "Categories/Index", map[string]any{
		"categories": categories,
		"filters": map[string]string{
			"search":    search,
			"is_active": rawActive,
		},
	}, h.opts.RenderHTML)
}

// Store menangani POST /categories.
func (h *CategoryHandler) Store(w http.ResponseWriter, r *http.Request) {
	var input services.CategoryInput
	if err := decodeStrictJSON(w, r, &input); err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			h.respondValidationError(w, r, valErr.Message, valErr.Errors)
			return
		}
		h.respondValidationError(w, r, "Format request kategori tidak valid.", map[string]string{"body": "Body JSON tidak valid."})
		return
	}

	if h.service == nil {
		h.logError(errors.New("category service nil pada CategoryHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan kategori belum tersedia.", nil)
		return
	}

	category, err := h.service.Create(r.Context(), input)
	if err != nil {
		h.handleServiceError(w, r, err, "Gagal menyimpan kategori baru.")
		return
	}

	if isInertiaHeader(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, "Kategori berhasil ditambahkan.") {
		return
	}
	writeJSONResponse(w, r, http.StatusCreated, map[string]any{
		"message":  "Kategori berhasil ditambahkan.",
		"category": category,
		"errors":   map[string]string{},
	})
}

// Update menangani PUT /categories/{id}.
func (h *CategoryHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusBadRequest, valErr.Message, valErr.Errors)
		return
	}

	var input services.CategoryInput
	if err := decodeStrictJSON(w, r, &input); err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			h.respondValidationError(w, r, valErr.Message, valErr.Errors)
			return
		}
		h.respondValidationError(w, r, "Format request kategori tidak valid.", map[string]string{"body": "Body JSON tidak valid."})
		return
	}

	if h.service == nil {
		h.logError(errors.New("category service nil pada CategoryHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan kategori belum tersedia.", nil)
		return
	}

	category, err := h.service.Update(r.Context(), id, input)
	if err != nil {
		h.handleServiceError(w, r, err, "Gagal memperbarui kategori.")
		return
	}

	if isInertiaHeader(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, "Kategori berhasil diperbarui.") {
		return
	}
	writeJSONResponse(w, r, http.StatusOK, map[string]any{
		"message":  "Kategori berhasil diperbarui.",
		"category": category,
		"errors":   map[string]string{},
	})
}

// Destroy menangani DELETE /categories/{id}.
func (h *CategoryHandler) Destroy(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusBadRequest, valErr.Message, valErr.Errors)
		return
	}

	if h.service == nil {
		h.logError(errors.New("category service nil pada CategoryHandler"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan kategori belum tersedia.", nil)
		return
	}

	if err := h.service.Delete(r.Context(), id); err != nil {
		h.handleServiceError(w, r, err, "Gagal menghapus kategori.")
		return
	}

	if isInertiaHeader(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, "Kategori berhasil dihapus.") {
		return
	}
	writeJSONResponse(w, r, http.StatusOK, map[string]any{
		"message": "Kategori berhasil dihapus.",
		"errors":  map[string]string{},
	})
}

func (h *CategoryHandler) handleServiceError(w http.ResponseWriter, r *http.Request, err error, fallbackMsg string) {
	var valErr *services.ValidationError
	if errors.As(err, &valErr) {
		h.respondValidationError(w, r, valErr.Message, valErr.Errors)
		return
	}
	if errors.Is(err, services.ErrNotFound) {
		writeAPIError(w, r, http.StatusNotFound, "Kategori tidak ditemukan.", nil)
		return
	}
	h.logError(err)
	writeAPIError(w, r, http.StatusInternalServerError, fallbackMsg, nil)
}

func (h *CategoryHandler) respondValidationError(w http.ResponseWriter, r *http.Request, message string, fieldErrors map[string]string) {
	if isInertiaHeader(r) && h.opts.OnValidationFlash != nil && h.opts.OnValidationFlash(w, r, message, fieldErrors) {
		return
	}
	writeAPIError(w, r, http.StatusUnprocessableEntity, message, fieldErrors)
}

func (h *CategoryHandler) logError(err error) {
	if h.opts.LogError != nil {
		h.opts.LogError(err)
	}
}
