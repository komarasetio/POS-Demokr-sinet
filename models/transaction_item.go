package models

import "time"

// TransactionItem merepresentasikan detail item pada tabel transaction_items.
// ProductName dan UnitPrice disimpan sebagai snapshot saat transaksi dibuat.
type TransactionItem struct {
	ID            int64     `json:"id"`
	TransactionID int64     `json:"transaction_id"`
	ProductID     int64     `json:"product_id"`
	ProductName   string    `json:"product_name"`
	UnitPrice     int64     `json:"unit_price"`
	Qty           int64     `json:"qty"`
	Subtotal      int64     `json:"subtotal"`
	Product       *Product  `json:"product,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}
