package models

import "time"

// Product merepresentasikan data produk pada tabel products.
// Price disimpan dalam satuan mata uang terkecil/bulat (mis. Rupiah) untuk menghindari error presisi float.
type Product struct {
	ID         int64     `json:"id"`
	CategoryID *int64    `json:"category_id,omitempty"`
	SKU        string    `json:"sku"`
	Barcode    string    `json:"barcode,omitempty"`
	Name       string    `json:"name"`
	Price      int64     `json:"price"`
	Stock      int64     `json:"stock"`
	IsActive   bool      `json:"is_active"`
	Category   *Category `json:"category,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
