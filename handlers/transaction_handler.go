package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"pos/models"
	"pos/services"
)

// TransactionStore mendefinisikan kontrak service pembacaan riwayat transaksi.
type TransactionStore interface {
	List(ctx context.Context, filter services.TransactionFilter) ([]models.Transaction, error)
	GetByID(ctx context.Context, id int64) (*models.Transaction, error)
}

// TransactionHandlerOptions menyediakan opsi opsional untuk tampilan struk & renderer Inertia.
type TransactionHandlerOptions struct {
	StoreName   string
	CashierName string
	RenderHTML  func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error
	LogError    func(err error)
}

// TransactionHandler menangani endpoint riwayat dan detail transaksi.
type TransactionHandler struct {
	service TransactionStore
	opts    TransactionHandlerOptions
}

// NewTransactionHandler membuat instance TransactionHandler baru.
func NewTransactionHandler(service TransactionStore, opts ...TransactionHandlerOptions) *TransactionHandler {
	var cfg TransactionHandlerOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if strings.TrimSpace(cfg.StoreName) == "" {
		cfg.StoreName = "Toko Demokr@sinet"
	}
	if strings.TrimSpace(cfg.CashierName) == "" {
		cfg.CashierName = "Kasir"
	}
	return &TransactionHandler{service: service, opts: cfg}
}

// Index menangani GET /transactions (daftar nota dengan filter tanggal & pencarian kode nota).
func (h *TransactionHandler) Index(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		h.logError(errors.New("transaction service nil pada TransactionHandler.Index"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan riwayat transaksi belum tersedia.", nil)
		return
	}

	search := strings.TrimSpace(r.URL.Query().Get("search"))
	startDate := strings.TrimSpace(r.URL.Query().Get("start_date"))
	endDate := strings.TrimSpace(r.URL.Query().Get("end_date"))
	paymentMethod := strings.TrimSpace(r.URL.Query().Get("payment_method"))

	transactions, err := h.service.List(r.Context(), services.TransactionFilter{
		Search:        search,
		StartDate:     startDate,
		EndDate:       endDate,
		PaymentMethod: paymentMethod,
	})
	if err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
			return
		}
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat riwayat transaksi.", nil)
		return
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "Transactions/Index", map[string]any{
		"transactions": transactions,
		"filters": map[string]string{
			"search":         search,
			"start_date":     startDate,
			"end_date":       endDate,
			"payment_method": paymentMethod,
		},
		"store_name":   h.opts.StoreName,
		"cashier_name": h.opts.CashierName,
	}, h.opts.RenderHTML)
}

// Show menangani GET /transactions/{id} (detail item transaksi untuk modal maupun halaman penuh).
func (h *TransactionHandler) Show(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r, "id")
	if err != nil {
		var valErr *services.ValidationError
		errors.As(err, &valErr)
		writeAPIError(w, r, http.StatusBadRequest, valErr.Message, valErr.Errors)
		return
	}

	if h.service == nil {
		h.logError(errors.New("transaction service nil pada TransactionHandler.Show"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan detail transaksi belum tersedia.", nil)
		return
	}

	tx, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, services.ErrNotFound) {
			writeAPIError(w, r, http.StatusNotFound, "Transaksi tidak ditemukan.", nil)
			return
		}
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat detail transaksi.", nil)
		return
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "Transactions/Show", map[string]any{
		"transaction":  tx,
		"store_name":   h.opts.StoreName,
		"cashier_name": h.opts.CashierName,
	}, h.opts.RenderHTML)
}

func (h *TransactionHandler) logError(err error) {
	if h.opts.LogError != nil {
		h.opts.LogError(err)
	}
}
