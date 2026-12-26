package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"pos/models"
	"pos/services"
)

const maxCheckoutBodyBytes = 1 << 20 // 1 MB

// CheckoutProcessor mendefinisikan kontrak service checkout yang dibutuhkan POSHandler.
type CheckoutProcessor interface {
	Checkout(ctx context.Context, req services.CheckoutRequest) (*models.Transaction, error)
}

// POSHandlerOptions menyediakan hook opsional untuk integrasi Inertia/logging dan data katalog halaman GET /pos.
type POSHandlerOptions struct {
	// Products memuat daftar produk aktif untuk layar kasir GET /pos.
	Products ProductStore
	// Categories memuat daftar kategori aktif untuk filter layar kasir GET /pos.
	Categories ProductCategoryLister
	// RenderHTML merender shell HTML awal Inertia untuk akses browser langsung ke GET /pos.
	RenderHTML func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error
	// OnValidationFlash dipanggil (opsional) saat request Inertia mengalami error validasi
	// apabila aplikasi menggunakan session flash + redirect 303.
	OnValidationFlash func(w http.ResponseWriter, r *http.Request, message string, fieldErrors map[string]string) bool
	// OnSuccessFlash dipanggil (opsional) saat checkout Inertia berhasil
	// apabila aplikasi menggunakan session flash + redirect 303.
	OnSuccessFlash func(w http.ResponseWriter, r *http.Request, tx *models.Transaction) bool
	// LogError mencatat error internal server tanpa membocorkannya ke respons HTTP.
	LogError func(err error)
}

// InertiaCheckoutResponse merepresentasikan struktur respons JSON yang kompatibel dengan Inertia.
type InertiaCheckoutResponse struct {
	Message     string              `json:"message"`
	Transaction *models.Transaction `json:"transaction,omitempty"`
	Errors      map[string]string   `json:"errors"`
}

// POSHandler menangani endpoint HTTP untuk alur kasir (POS).
type POSHandler struct {
	checkoutService CheckoutProcessor
	opts            POSHandlerOptions
}

// NewPOSHandler membuat instance POSHandler baru.
func NewPOSHandler(checkoutService CheckoutProcessor, opts ...POSHandlerOptions) *POSHandler {
	var cfg POSHandlerOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	return &POSHandler{
		checkoutService: checkoutService,
		opts:            cfg,
	}
}

// Index menangani GET /pos untuk menampilkan layar kasir (daftar produk & filter kategori aktif).
func (h *POSHandler) Index(w http.ResponseWriter, r *http.Request) {
	if h.opts.Products == nil {
		h.logError(errors.New("product service nil pada POSHandler.Index"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan katalog POS belum tersedia.", nil)
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))
	rawCategoryID := strings.TrimSpace(r.URL.Query().Get("category_id"))

	categoryID, err := parseOptionalInt64Query(rawCategoryID, "category_id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
		return
	}

	onlyActive := true
	products, err := h.opts.Products.List(r.Context(), services.ProductFilter{
		Search:     search,
		CategoryID: categoryID,
		IsActive:   &onlyActive,
	})
	if err != nil {
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat produk untuk kasir.", nil)
		return
	}

	categories := make([]models.Category, 0)
	if h.opts.Categories != nil {
		cats, catErr := h.opts.Categories.List(r.Context(), services.CategoryFilter{IsActive: &onlyActive})
		if catErr != nil {
			h.logError(catErr)
			writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat kategori untuk kasir.", nil)
			return
		}
		categories = cats
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "POS/Index", map[string]any{
		"products":   products,
		"categories": categories,
		"filters": map[string]string{
			"search":      search,
			"category_id": rawCategoryID,
		},
	}, h.opts.RenderHTML)
}

// Checkout menangani POST /pos/checkout.
func (h *POSHandler) Checkout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeInertiaJSON(w, r, http.StatusMethodNotAllowed, InertiaCheckoutResponse{
			Message: "Metode HTTP tidak diizinkan.",
			Errors:  map[string]string{"method": "Gunakan metode POST untuk checkout."},
		})
		return
	}

	req, err := decodeCheckoutRequest(w, r)
	if err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			h.respondValidationError(w, r, valErr.Message, valErr.Errors)
			return
		}
		h.respondValidationError(w, r, "Format request checkout tidak valid.", map[string]string{
			"body": "Body JSON tidak valid atau tidak dapat dibaca.",
		})
		return
	}

	if h.checkoutService == nil {
		h.logError(errors.New("checkout service nil pada POSHandler"))
		writeInertiaJSON(w, r, http.StatusInternalServerError, InertiaCheckoutResponse{
			Message: "Layanan checkout belum tersedia.",
			Errors:  map[string]string{},
		})
		return
	}

	transaction, err := h.checkoutService.Checkout(r.Context(), req)
	if err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			h.respondValidationError(w, r, valErr.Message, valErr.Errors)
			return
		}

		h.logError(err)
		writeInertiaJSON(w, r, http.StatusInternalServerError, InertiaCheckoutResponse{
			Message: "Terjadi kesalahan saat memproses transaksi checkout. Silakan coba lagi.",
			Errors:  map[string]string{},
		})
		return
	}

	if isInertiaRequest(r) && h.opts.OnSuccessFlash != nil && h.opts.OnSuccessFlash(w, r, transaction) {
		return
	}

	writeInertiaJSON(w, r, http.StatusCreated, InertiaCheckoutResponse{
		Message:     "Transaksi checkout berhasil disimpan.",
		Transaction: transaction,
		Errors:      map[string]string{},
	})
}

func (h *POSHandler) respondValidationError(w http.ResponseWriter, r *http.Request, message string, fieldErrors map[string]string) {
	if fieldErrors == nil {
		fieldErrors = map[string]string{}
	}
	if isInertiaRequest(r) && h.opts.OnValidationFlash != nil && h.opts.OnValidationFlash(w, r, message, fieldErrors) {
		return
	}
	writeInertiaJSON(w, r, http.StatusUnprocessableEntity, InertiaCheckoutResponse{
		Message: message,
		Errors:  fieldErrors,
	})
}

func (h *POSHandler) logError(err error) {
	if h.opts.LogError != nil {
		h.opts.LogError(err)
	}
}

func decodeCheckoutRequest(w http.ResponseWriter, r *http.Request) (services.CheckoutRequest, error) {
	var req services.CheckoutRequest

	if r.Body == nil {
		return req, services.NewValidationError("Data checkout wajib dikirim.", map[string]string{
			"body": "Body request tidak boleh kosong.",
		})
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxCheckoutBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return req, services.NewValidationError("Ukuran payload terlalu besar.", map[string]string{
				"body": "Ukuran body request melebihi batas maksimal 1 MB.",
			})
		}
		if errors.Is(err, io.EOF) {
			return req, services.NewValidationError("Data checkout wajib dikirim.", map[string]string{
				"body": "Body JSON tidak boleh kosong.",
			})
		}

		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			field := typeErr.Field
			if field == "" {
				field = "body"
			}
			return req, services.NewValidationError("Tipe data input tidak valid.", map[string]string{
				field: fmt.Sprintf("Field '%s' memiliki tipe data yang tidak sesuai.", field),
			})
		}

		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			return req, services.NewValidationError("Terdapat field yang tidak dikenali.", map[string]string{
				field: fmt.Sprintf("Field '%s' tidak didukung.", field),
			})
		}

		return req, services.NewValidationError("Format JSON tidak valid.", map[string]string{
			"body": "Pastikan payload dikirim dalam format JSON yang valid.",
		})
	}

	// Tolak trailing data setelah objek JSON pertama.
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return req, services.NewValidationError("Format JSON tidak valid.", map[string]string{
			"body": "Payload hanya boleh berisi satu objek JSON.",
		})
	}

	return req, nil
}

func isInertiaRequest(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Inertia")), "true")
}

func writeInertiaJSON(w http.ResponseWriter, r *http.Request, status int, payload InertiaCheckoutResponse) {
	w.Header().Set("Vary", "X-Inertia")
	if isInertiaRequest(r) {
		w.Header().Set("X-Inertia", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
