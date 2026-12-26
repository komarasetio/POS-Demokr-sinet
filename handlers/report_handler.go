package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"pos/services"
)

// ReportGenerator mendefinisikan kontrak service laporan penjualan.
type ReportGenerator interface {
	Generate(ctx context.Context, filter services.ReportFilter) (*services.SalesReport, error)
}

// ReportHandlerOptions menyimpan konfigurasi opsional untuk ReportHandler.
type ReportHandlerOptions struct {
	StoreName  string
	RenderHTML func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error
	LogError   func(err error)
}

// ReportHandler menangani endpoint laporan penjualan GET /reports.
type ReportHandler struct {
	service ReportGenerator
	opts    ReportHandlerOptions
}

// NewReportHandler membuat instance ReportHandler baru.
func NewReportHandler(service ReportGenerator, opts ...ReportHandlerOptions) *ReportHandler {
	var cfg ReportHandlerOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if strings.TrimSpace(cfg.StoreName) == "" {
		cfg.StoreName = "Toko Demokr@sinet"
	}
	return &ReportHandler{service: service, opts: cfg}
}

// Index menangani GET /reports?period=daily|weekly|monthly|yearly.
func (h *ReportHandler) Index(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		h.logError(errors.New("report service nil pada ReportHandler.Index"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan laporan belum tersedia.", nil)
		return
	}

	period := strings.TrimSpace(r.URL.Query().Get("period"))
	startDate := strings.TrimSpace(r.URL.Query().Get("start_date"))
	endDate := strings.TrimSpace(r.URL.Query().Get("end_date"))

	report, err := h.service.Generate(r.Context(), services.ReportFilter{
		Period:    period,
		StartDate: startDate,
		EndDate:   endDate,
	})
	if err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
			return
		}
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal menyusun laporan penjualan.", nil)
		return
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "Reports/Index", map[string]any{
		"report":     report,
		"store_name": h.opts.StoreName,
	}, h.opts.RenderHTML)
}

func (h *ReportHandler) logError(err error) {
	if h.opts.LogError != nil {
		h.opts.LogError(err)
	}
}
