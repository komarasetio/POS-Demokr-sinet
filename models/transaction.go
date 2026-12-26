package models

import "time"

const (
	TransactionStatusCompleted = "completed"
	TransactionStatusVoided    = "voided"
)

const (
	PaymentMethodCash     = "cash"
	PaymentMethodQRIS     = "qris"
	PaymentMethodTransfer = "transfer"
	PaymentMethodCard     = "card"
)

// Transaction merepresentasikan header transaksi kasir pada tabel transactions.
// Seluruh nominal disimpan sebagai integer (int64) agar perhitungan uang akurat.
type Transaction struct {
	ID             int64             `json:"id"`
	InvoiceNumber  string            `json:"invoice_number"`
	IdempotencyKey string            `json:"idempotency_key,omitempty"`
	Subtotal       int64             `json:"subtotal"`
	Discount       int64             `json:"discount"`
	Total          int64             `json:"total"`
	PaidAmount     int64             `json:"paid_amount"`
	ChangeAmount   int64             `json:"change_amount"`
	PaymentMethod  string            `json:"payment_method"`
	Status         string            `json:"status"`
	Notes          string            `json:"notes,omitempty"`
	Items          []TransactionItem `json:"items,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
}
