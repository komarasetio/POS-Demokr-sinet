PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS transaction_items (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    transaction_id INTEGER NOT NULL,
    product_id     INTEGER NOT NULL,
    product_name   TEXT    NOT NULL,
    unit_price     INTEGER NOT NULL CHECK (unit_price >= 0),
    qty            INTEGER NOT NULL CHECK (qty > 0),
    subtotal       INTEGER NOT NULL CHECK (subtotal >= 0),
    created_at     TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (transaction_id) REFERENCES transactions (id) ON DELETE CASCADE,
    FOREIGN KEY (product_id)     REFERENCES products (id)     ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_transaction_items_transaction_id ON transaction_items (transaction_id);
CREATE INDEX IF NOT EXISTS idx_transaction_items_product_id     ON transaction_items (product_id);
