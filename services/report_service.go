package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"pos/models"
)

const (
	ReportPeriodDaily   = "daily"
	ReportPeriodWeekly  = "weekly"
	ReportPeriodMonthly = "monthly"
	ReportPeriodYearly  = "yearly"
	ReportPeriodCustom  = "custom"
)

// ReportServiceOptions menyimpan opsi database-agnostic untuk ReportService.
type ReportServiceOptions struct {
	Placeholder PlaceholderStyle
	Location    *time.Location
	Now         func() time.Time
}

// SQLiteReportOptions mengembalikan preset default untuk SQLite lokal.
func SQLiteReportOptions() ReportServiceOptions {
	return ReportServiceOptions{
		Placeholder: PlaceholderQuestion,
		Location:    time.Local,
	}
}

// PostgresReportOptions mengembalikan preset default untuk PostgreSQL produksi.
func PostgresReportOptions() ReportServiceOptions {
	return ReportServiceOptions{
		Placeholder: PlaceholderDollar,
		Location:    time.Local,
	}
}

// ReportFilter menyimpan parameter periode laporan penjualan.
type ReportFilter struct {
	Period    string
	StartDate string
	EndDate   string
}

// PaymentSummary merangkum total penjualan per metode pembayaran.
type PaymentSummary struct {
	PaymentMethod string `json:"payment_method"`
	Count         int64  `json:"count"`
	Total         int64  `json:"total"`
}

// TopProductSummary merangkum produk terlaris pada periode laporan.
type TopProductSummary struct {
	ProductName string `json:"product_name"`
	QtySold     int64  `json:"qty_sold"`
	Revenue     int64  `json:"revenue"`
}

// SalesReport merepresentasikan ringkasan dan rincian laporan penjualan.
type SalesReport struct {
	Period            string               `json:"period"`
	PeriodLabel       string               `json:"period_label"`
	StartDate         string               `json:"start_date"`
	EndDate           string               `json:"end_date"`
	TotalTransactions int64                `json:"total_transactions"`
	TotalSubtotal     int64                `json:"total_subtotal"`
	TotalDiscount     int64                `json:"total_discount"`
	TotalRevenue      int64                `json:"total_revenue"`
	AverageTicket     int64                `json:"average_ticket"`
	ByPaymentMethod   []PaymentSummary     `json:"by_payment_method"`
	TopProducts       []TopProductSummary  `json:"top_products"`
	Transactions      []models.Transaction `json:"transactions"`
}

// ReportService menghasilkan laporan penjualan untuk keperluan tampilan & cetak PDF.
type ReportService struct {
	db   *sql.DB
	opts ReportServiceOptions
}

// NewReportService membuat instance ReportService baru.
func NewReportService(db *sql.DB, opts ...ReportServiceOptions) *ReportService {
	cfg := SQLiteReportOptions()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &ReportService{db: db, opts: cfg}
}

// Generate menyusun laporan penjualan berdasarkan periode (daily, weekly, monthly, yearly, atau rentang tanggal).
func (s *ReportService) Generate(ctx context.Context, filter ReportFilter) (*SalesReport, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	period, label, startLocal, endLocal, err := resolveReportRange(filter, s.opts.Now().In(s.opts.Location), s.opts.Location)
	if err != nil {
		return nil, err
	}

	startBound := startLocal.UTC()
	endBound := endLocal.AddDate(0, 0, 1).UTC()

	dateClause, dateArgs := s.buildDateWhere(startBound, endBound)

	txQuery := fmt.Sprintf(
		`SELECT id, invoice_number, idempotency_key, subtotal, discount, total, paid_amount, change_amount, payment_method, status, notes, created_at, updated_at
		 FROM transactions
		 WHERE status <> 'voided' AND %s
		 ORDER BY created_at DESC, id DESC`,
		dateClause,
	)

	rows, err := s.db.QueryContext(ctx, rebindQuery(txQuery, s.opts.Placeholder), dateArgs...)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat transaksi laporan: %w", err)
	}
	defer rows.Close()

	report := &SalesReport{
		Period:          period,
		PeriodLabel:     label,
		StartDate:       startLocal.Format("2006-01-02"),
		EndDate:         endLocal.Format("2006-01-02"),
		ByPaymentMethod: make([]PaymentSummary, 0),
		TopProducts:     make([]TopProductSummary, 0),
		Transactions:    make([]models.Transaction, 0),
	}

	paymentMap := make(map[string]*PaymentSummary)
	for rows.Next() {
		tx, scanErr := scanTransactionRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("gagal membaca transaksi laporan: %w", scanErr)
		}
		report.Transactions = append(report.Transactions, tx)
		report.TotalTransactions++
		report.TotalSubtotal += tx.Subtotal
		report.TotalDiscount += tx.Discount
		report.TotalRevenue += tx.Total

		pmKey := strings.ToLower(tx.PaymentMethod)
		entry, ok := paymentMap[pmKey]
		if !ok {
			entry = &PaymentSummary{PaymentMethod: pmKey}
			paymentMap[pmKey] = entry
		}
		entry.Count++
		entry.Total += tx.Total
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gagal membaca hasil transaksi laporan: %w", err)
	}

	if report.TotalTransactions > 0 {
		report.AverageTicket = report.TotalRevenue / report.TotalTransactions
	}
	for _, method := range []string{models.PaymentMethodCash, models.PaymentMethodQRIS, models.PaymentMethodTransfer, models.PaymentMethodCard} {
		if entry, ok := paymentMap[method]; ok {
			report.ByPaymentMethod = append(report.ByPaymentMethod, *entry)
		}
	}

	topClause, topArgs := s.buildPrefixedDateWhere("t", startBound, endBound)
	topQuery := fmt.Sprintf(
		`SELECT ti.product_name, SUM(ti.qty) AS qty_sold, SUM(ti.subtotal) AS revenue
		 FROM transaction_items ti
		 INNER JOIN transactions t ON t.id = ti.transaction_id
		 WHERE t.status <> 'voided' AND %s
		 GROUP BY ti.product_name
		 ORDER BY qty_sold DESC, revenue DESC
		 LIMIT 10`,
		topClause,
	)

	topRows, err := s.db.QueryContext(ctx, rebindQuery(topQuery, s.opts.Placeholder), topArgs...)
	if err != nil {
		return nil, fmt.Errorf("gagal memuat produk terlaris: %w", err)
	}
	defer topRows.Close()

	for topRows.Next() {
		var tp TopProductSummary
		if err := topRows.Scan(&tp.ProductName, &tp.QtySold, &tp.Revenue); err != nil {
			return nil, fmt.Errorf("gagal membaca produk terlaris: %w", err)
		}
		report.TopProducts = append(report.TopProducts, tp)
	}
	if err := topRows.Err(); err != nil {
		return nil, fmt.Errorf("gagal membaca daftar produk terlaris: %w", err)
	}

	return report, nil
}

func (s *ReportService) buildDateWhere(startUTC, endUTC time.Time) (string, []any) {
	if s.opts.Placeholder == PlaceholderDollar {
		return "created_at >= ? AND created_at < ?", []any{startUTC, endUTC}
	}
	return "substr(created_at, 1, 19) >= ? AND substr(created_at, 1, 19) < ?", []any{
		startUTC.Format("2006-01-02 15:04:05"),
		endUTC.Format("2006-01-02 15:04:05"),
	}
}

func (s *ReportService) buildPrefixedDateWhere(alias string, startUTC, endUTC time.Time) (string, []any) {
	if s.opts.Placeholder == PlaceholderDollar {
		return fmt.Sprintf("%s.created_at >= ? AND %s.created_at < ?", alias, alias), []any{startUTC, endUTC}
	}
	return fmt.Sprintf("substr(%s.created_at, 1, 19) >= ? AND substr(%s.created_at, 1, 19) < ?", alias, alias), []any{
		startUTC.Format("2006-01-02 15:04:05"),
		endUTC.Format("2006-01-02 15:04:05"),
	}
}

func resolveReportRange(filter ReportFilter, now time.Time, loc *time.Location) (string, string, time.Time, time.Time, error) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	rawStart := strings.TrimSpace(filter.StartDate)
	rawEnd := strings.TrimSpace(filter.EndDate)

	if rawStart != "" || rawEnd != "" {
		startPtr, endPtr, err := parseTransactionDateRange(rawStart, rawEnd, loc)
		if err != nil {
			return "", "", time.Time{}, time.Time{}, err
		}
		sDate := today
		if startPtr != nil {
			sDate = startPtr.In(loc)
		}
		eDate := today
		if endPtr != nil {
			eDate = endPtr.In(loc).AddDate(0, 0, -1)
		}
		return ReportPeriodCustom, "Rentang Tanggal Kustom", sDate, eDate, nil
	}

	period := strings.ToLower(strings.TrimSpace(filter.Period))
	if period == "" {
		period = ReportPeriodDaily
	}

	switch period {
	case ReportPeriodDaily:
		return ReportPeriodDaily, "Harian (Hari Ini)", today, today, nil
	case ReportPeriodWeekly:
		return ReportPeriodWeekly, "Mingguan (7 Hari Terakhir)", today.AddDate(0, 0, -6), today, nil
	case ReportPeriodMonthly:
		firstOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		return ReportPeriodMonthly, "Bulanan (Bulan Ini)", firstOfMonth, today, nil
	case ReportPeriodYearly:
		firstOfYear := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)
		return ReportPeriodYearly, fmt.Sprintf("Tahunan (%d)", now.Year()), firstOfYear, today, nil
	default:
		return "", "", time.Time{}, time.Time{}, NewValidationError("Periode laporan tidak valid.", map[string]string{
			"period": "Gunakan salah satu periode: daily, weekly, monthly, yearly.",
		})
	}
}
