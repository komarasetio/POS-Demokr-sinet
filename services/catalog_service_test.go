package services

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sort"
	"strings"
	"testing"
	"time"

	"pos/models"
)

type catalogMemState struct {
	categories map[int64]models.Category
	products   map[int64]models.Product
	txItemRefs map[int64]int64 // product_id -> count
	nextCatID  int64
	nextProdID int64
}

func newCatalogMemState() *catalogMemState {
	return &catalogMemState{
		categories: make(map[int64]models.Category),
		products:   make(map[int64]models.Product),
		txItemRefs: make(map[int64]int64),
	}
}

type catalogConnector struct {
	state *catalogMemState
}

func (c *catalogConnector) Connect(context.Context) (driver.Conn, error) {
	return &catalogConn{st: c.state}, nil
}

func (c *catalogConnector) Driver() driver.Driver { return nil }

type catalogConn struct {
	st *catalogMemState
}

func (c *catalogConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *catalogConn) Close() error                        { return nil }
func (c *catalogConn) Begin() (driver.Tx, error)           { return nil, errors.New("not implemented") }

func (c *catalogConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	switch {
	case strings.Contains(query, "SELECT COUNT(1) FROM categories WHERE LOWER(slug) = LOWER(?)") ||
		strings.Contains(query, "SELECT COUNT(1) FROM categories WHERE LOWER(slug) = LOWER($1)"):
		slug := strings.ToLower(args[0].Value.(string))
		var excludeID int64
		if len(args) > 1 {
			excludeID = args[1].Value.(int64)
		}
		var count int64
		for _, cat := range c.st.categories {
			if strings.ToLower(cat.Slug) == slug && cat.ID != excludeID {
				count++
			}
		}
		return &memRows{cols: []string{"count"}, rows: [][]driver.Value{{count}}}, nil

	case strings.Contains(query, "SELECT COUNT(1) FROM categories WHERE id ="):
		id := args[0].Value.(int64)
		var count int64
		if _, ok := c.st.categories[id]; ok {
			count = 1
		}
		return &memRows{cols: []string{"count"}, rows: [][]driver.Value{{count}}}, nil

	case strings.Contains(query, "SELECT COUNT(1) FROM products WHERE category_id ="):
		catID := args[0].Value.(int64)
		var count int64
		for _, p := range c.st.products {
			if p.CategoryID != nil && *p.CategoryID == catID {
				count++
			}
		}
		return &memRows{cols: []string{"count"}, rows: [][]driver.Value{{count}}}, nil

	case strings.Contains(query, "SELECT COUNT(1) FROM products WHERE LOWER(sku) = LOWER("):
		sku := strings.ToLower(args[0].Value.(string))
		var excludeID int64
		if len(args) > 1 {
			excludeID = args[1].Value.(int64)
		}
		var count int64
		for _, p := range c.st.products {
			if strings.ToLower(p.SKU) == sku && p.ID != excludeID {
				count++
			}
		}
		return &memRows{cols: []string{"count"}, rows: [][]driver.Value{{count}}}, nil

	case strings.Contains(query, "SELECT COUNT(1) FROM products WHERE barcode ="):
		barcode := args[0].Value.(string)
		var excludeID int64
		if len(args) > 1 {
			excludeID = args[1].Value.(int64)
		}
		var count int64
		for _, p := range c.st.products {
			if p.Barcode == barcode && p.ID != excludeID {
				count++
			}
		}
		return &memRows{cols: []string{"count"}, rows: [][]driver.Value{{count}}}, nil

	case strings.Contains(query, "SELECT COUNT(1) FROM transaction_items WHERE product_id ="):
		prodID := args[0].Value.(int64)
		return &memRows{cols: []string{"count"}, rows: [][]driver.Value{{c.st.txItemRefs[prodID]}}}, nil

	case strings.Contains(query, "FROM categories WHERE id ="):
		id := args[0].Value.(int64)
		cols := []string{"id", "name", "slug", "description", "is_active", "created_at", "updated_at"}
		cat, ok := c.st.categories[id]
		if !ok {
			return &memRows{cols: cols}, nil
		}
		return &memRows{
			cols: cols,
			rows: [][]driver.Value{{cat.ID, cat.Name, cat.Slug, cat.Description, cat.IsActive, cat.CreatedAt, cat.UpdatedAt}},
		}, nil

	case strings.Contains(query, "FROM categories"):
		var search string
		var filterActive *bool
		argIdx := 0
		if strings.Contains(query, "LIKE") {
			search = strings.Trim(args[argIdx].Value.(string), "%")
			argIdx += 2
		}
		if strings.Contains(query, "is_active =") {
			v := args[argIdx].Value.(bool)
			filterActive = &v
		}
		var items []models.Category
		for _, cat := range c.st.categories {
			if search != "" &&
				!strings.Contains(strings.ToLower(cat.Name), search) &&
				!strings.Contains(strings.ToLower(cat.Slug), search) {
				continue
			}
			if filterActive != nil && cat.IsActive != *filterActive {
				continue
			}
			items = append(items, cat)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
		rows := make([][]driver.Value, 0, len(items))
		for _, cat := range items {
			rows = append(rows, []driver.Value{cat.ID, cat.Name, cat.Slug, cat.Description, cat.IsActive, cat.CreatedAt, cat.UpdatedAt})
		}
		return &memRows{cols: []string{"id", "name", "slug", "description", "is_active", "created_at", "updated_at"}, rows: rows}, nil

	case strings.Contains(query, "INSERT INTO categories") && strings.Contains(query, "RETURNING id"):
		id := c.insertCategory(args)
		return &memRows{cols: []string{"id"}, rows: [][]driver.Value{{id}}}, nil

	case strings.Contains(query, "INSERT INTO products") && strings.Contains(query, "RETURNING id"):
		id := c.insertProduct(args)
		return &memRows{cols: []string{"id"}, rows: [][]driver.Value{{id}}}, nil

	case strings.Contains(query, "FROM products p") && strings.Contains(query, "WHERE p.id ="):
		id := args[0].Value.(int64)
		p, ok := c.st.products[id]
		cols := []string{"id", "category_id", "sku", "barcode", "name", "price", "stock", "is_active", "created_at", "updated_at", "cid", "cname", "cslug"}
		if !ok {
			return &memRows{cols: cols}, nil
		}
		return &memRows{cols: cols, rows: [][]driver.Value{c.productRow(p)}}, nil

	case strings.Contains(query, "FROM products p"):
		var search string
		var catFilter *int64
		var activeFilter *bool
		argIdx := 0
		if strings.Contains(query, "LIKE") {
			search = strings.Trim(args[argIdx].Value.(string), "%")
			argIdx += 3
		}
		if strings.Contains(query, "p.category_id =") {
			v := args[argIdx].Value.(int64)
			catFilter = &v
			argIdx++
		}
		if strings.Contains(query, "p.is_active =") {
			v := args[argIdx].Value.(bool)
			activeFilter = &v
		}
		var items []models.Product
		for _, p := range c.st.products {
			if search != "" &&
				!strings.Contains(strings.ToLower(p.Name), search) &&
				!strings.Contains(strings.ToLower(p.SKU), search) &&
				!strings.Contains(strings.ToLower(p.Barcode), search) {
				continue
			}
			if catFilter != nil && (p.CategoryID == nil || *p.CategoryID != *catFilter) {
				continue
			}
			if activeFilter != nil && p.IsActive != *activeFilter {
				continue
			}
			items = append(items, p)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
		rows := make([][]driver.Value, 0, len(items))
		for _, p := range items {
			rows = append(rows, c.productRow(p))
		}
		cols := []string{"id", "category_id", "sku", "barcode", "name", "price", "stock", "is_active", "created_at", "updated_at", "cid", "cname", "cslug"}
		return &memRows{cols: cols, rows: rows}, nil

	default:
		return nil, errors.New("unexpected catalog query: " + query)
	}
}

func (c *catalogConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	switch {
	case strings.Contains(query, "INSERT INTO categories"):
		id := c.insertCategory(args)
		return memResult{lastInsertID: id, rowsAffected: 1}, nil
	case strings.Contains(query, "UPDATE categories"):
		id := args[5].Value.(int64)
		cat := c.st.categories[id]
		cat.Name = args[0].Value.(string)
		cat.Slug = args[1].Value.(string)
		cat.Description = args[2].Value.(string)
		cat.IsActive = args[3].Value.(bool)
		cat.UpdatedAt = args[4].Value.(time.Time)
		c.st.categories[id] = cat
		return memResult{rowsAffected: 1}, nil
	case strings.Contains(query, "DELETE FROM categories"):
		id := args[0].Value.(int64)
		if _, ok := c.st.categories[id]; !ok {
			return memResult{rowsAffected: 0}, nil
		}
		delete(c.st.categories, id)
		return memResult{rowsAffected: 1}, nil
	case strings.Contains(query, "INSERT INTO products"):
		id := c.insertProduct(args)
		return memResult{lastInsertID: id, rowsAffected: 1}, nil
	case strings.Contains(query, "UPDATE products"):
		id := args[8].Value.(int64)
		p := c.st.products[id]
		if v, ok := args[0].Value.(int64); ok {
			p.CategoryID = &v
		} else {
			p.CategoryID = nil
		}
		p.SKU = args[1].Value.(string)
		if v, ok := args[2].Value.(string); ok {
			p.Barcode = v
		} else {
			p.Barcode = ""
		}
		p.Name = args[3].Value.(string)
		p.Price = args[4].Value.(int64)
		p.Stock = args[5].Value.(int64)
		p.IsActive = args[6].Value.(bool)
		p.UpdatedAt = args[7].Value.(time.Time)
		c.st.products[id] = p
		return memResult{rowsAffected: 1}, nil
	case strings.Contains(query, "DELETE FROM products"):
		id := args[0].Value.(int64)
		if _, ok := c.st.products[id]; !ok {
			return memResult{rowsAffected: 0}, nil
		}
		delete(c.st.products, id)
		return memResult{rowsAffected: 1}, nil
	default:
		return nil, io.EOF
	}
}

func (c *catalogConn) insertCategory(args []driver.NamedValue) int64 {
	c.st.nextCatID++
	id := c.st.nextCatID
	c.st.categories[id] = models.Category{
		ID:          id,
		Name:        args[0].Value.(string),
		Slug:        args[1].Value.(string),
		Description: args[2].Value.(string),
		IsActive:    args[3].Value.(bool),
		CreatedAt:   args[4].Value.(time.Time),
		UpdatedAt:   args[5].Value.(time.Time),
	}
	return id
}

func (c *catalogConn) insertProduct(args []driver.NamedValue) int64 {
	c.st.nextProdID++
	id := c.st.nextProdID
	p := models.Product{
		ID:        id,
		SKU:       args[1].Value.(string),
		Name:      args[3].Value.(string),
		Price:     args[4].Value.(int64),
		Stock:     args[5].Value.(int64),
		IsActive:  args[6].Value.(bool),
		CreatedAt: args[7].Value.(time.Time),
		UpdatedAt: args[8].Value.(time.Time),
	}
	if v, ok := args[0].Value.(int64); ok {
		catID := v
		p.CategoryID = &catID
	}
	if v, ok := args[2].Value.(string); ok {
		p.Barcode = v
	}
	c.st.products[id] = p
	return id
}

func (c *catalogConn) productRow(p models.Product) []driver.Value {
	var catIDVal, cidVal, cnameVal, cslugVal driver.Value
	if p.CategoryID != nil {
		catIDVal = *p.CategoryID
		if cat, ok := c.st.categories[*p.CategoryID]; ok {
			cidVal = cat.ID
			cnameVal = cat.Name
			cslugVal = cat.Slug
		}
	}
	var barcodeVal driver.Value
	if p.Barcode != "" {
		barcodeVal = p.Barcode
	}
	return []driver.Value{
		p.ID, catIDVal, p.SKU, barcodeVal, p.Name, p.Price, p.Stock, p.IsActive, p.CreatedAt, p.UpdatedAt,
		cidVal, cnameVal, cslugVal,
	}
}

func openCatalogMemDB(st *catalogMemState) *sql.DB {
	return sql.OpenDB(&catalogConnector{state: st})
}

func boolPtr(v bool) *bool { return &v }

func TestCategoryCRUDAndValidation(t *testing.T) {
	st := newCatalogMemState()
	db := openCatalogMemDB(st)
	defer db.Close()

	svc := NewCategoryService(db, SQLiteCategoryOptions())
	ctx := context.Background()

	// Create dengan slug otomatis
	cat, err := svc.Create(ctx, CategoryInput{
		Name:        "Minuman Dingin",
		Description: "Aneka es",
	})
	if err != nil {
		t.Fatalf("create category failed: %v", err)
	}
	if cat.Slug != "minuman-dingin" || !cat.IsActive {
		t.Fatalf("unexpected created category: %+v", cat)
	}

	// Validasi nama kosong
	_, err = svc.Create(ctx, CategoryInput{Name: "   "})
	var valErr *ValidationError
	if !errors.As(err, &valErr) || valErr.Errors["name"] == "" {
		t.Fatalf("expected name validation error, got %v", err)
	}

	// Validasi slug duplikat
	_, err = svc.Create(ctx, CategoryInput{Name: "Minuman Dingin"})
	if !errors.As(err, &valErr) || valErr.Errors["slug"] == "" {
		t.Fatalf("expected duplicate slug error, got %v", err)
	}

	// Update
	updated, err := svc.Update(ctx, cat.ID, CategoryInput{
		Name:     "Minuman Segar",
		IsActive: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("update category failed: %v", err)
	}
	if updated.Name != "Minuman Segar" || updated.Slug != "minuman-segar" || updated.IsActive {
		t.Fatalf("unexpected updated category: %+v", updated)
	}

	// List dengan pencarian & filter status
	list, err := svc.List(ctx, CategoryFilter{Search: "segar", IsActive: boolPtr(false)})
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 matching category, got %d (err=%v)", len(list), err)
	}

	// Delete gagal bila masih dipakai produk
	catID := cat.ID
	st.products[1] = models.Product{ID: 1, CategoryID: &catID, SKU: "MNM-001", Name: "Es Teh", Price: 8000, Stock: 10, IsActive: true}
	err = svc.Delete(ctx, cat.ID)
	if !errors.As(err, &valErr) || valErr.Errors["category"] == "" {
		t.Fatalf("expected FK restriction error on delete, got %v", err)
	}

	// Delete berhasil setelah produk dilepas
	delete(st.products, 1)
	if err := svc.Delete(ctx, cat.ID); err != nil {
		t.Fatalf("expected delete success, got %v", err)
	}
	if _, err := svc.GetByID(ctx, cat.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestProductCRUDAndValidation(t *testing.T) {
	st := newCatalogMemState()
	db := openCatalogMemDB(st)
	defer db.Close()

	catSvc := NewCategoryService(db, SQLiteCategoryOptions())
	prodSvc := NewProductService(db, SQLiteProductOptions())
	ctx := context.Background()

	cat, err := catSvc.Create(ctx, CategoryInput{Name: "Minuman"})
	if err != nil {
		t.Fatalf("seed category failed: %v", err)
	}

	// Create valid
	prod, err := prodSvc.Create(ctx, ProductInput{
		CategoryID: &cat.ID,
		SKU:        "MNM-001",
		Barcode:    "8991001000011",
		Name:       "Kopi Hitam",
		Price:      int64Ptr(15000),
		Stock:      int64Ptr(20),
	})
	if err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	if prod.Category == nil || prod.Category.Name != "Minuman" || prod.Price != 15000 {
		t.Fatalf("unexpected created product: %+v", prod)
	}

	// Validasi input negatif, kosong, duplikat SKU & barcode, kategori tidak ada
	tests := []struct {
		name      string
		input     ProductInput
		wantField string
	}{
		{
			name:      "empty name",
			input:     ProductInput{SKU: "X-1", Name: "", Price: int64Ptr(1000), Stock: int64Ptr(1)},
			wantField: "name",
		},
		{
			name:      "negative price",
			input:     ProductInput{SKU: "X-2", Name: "Teh", Price: int64Ptr(-500), Stock: int64Ptr(1)},
			wantField: "price",
		},
		{
			name:      "negative stock",
			input:     ProductInput{SKU: "X-3", Name: "Teh", Price: int64Ptr(1000), Stock: int64Ptr(-1)},
			wantField: "stock",
		},
		{
			name:      "missing price",
			input:     ProductInput{SKU: "X-4", Name: "Teh", Stock: int64Ptr(1)},
			wantField: "price",
		},
		{
			name:      "duplicate sku case-insensitive",
			input:     ProductInput{SKU: "mnm-001", Name: "Kopi Baru", Price: int64Ptr(12000), Stock: int64Ptr(5)},
			wantField: "sku",
		},
		{
			name:      "duplicate barcode",
			input:     ProductInput{SKU: "MNM-002", Barcode: "8991001000011", Name: "Kopi Baru", Price: int64Ptr(12000), Stock: int64Ptr(5)},
			wantField: "barcode",
		},
		{
			name:      "unknown category",
			input:     ProductInput{CategoryID: int64Ptr(999), SKU: "MNM-003", Name: "Susu", Price: int64Ptr(10000), Stock: int64Ptr(5)},
			wantField: "category_id",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := prodSvc.Create(ctx, tc.input)
			var valErr *ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("expected *ValidationError, got %T (%v)", err, err)
			}
			if valErr.Errors[tc.wantField] == "" {
				t.Fatalf("expected field error %q, got %v", tc.wantField, valErr.Errors)
			}
		})
	}

	// List berdasarkan nama, SKU, dan barcode
	for _, query := range []string{"kopi", "mnm-001", "8991001"} {
		items, err := prodSvc.List(ctx, ProductFilter{Search: query, CategoryID: &cat.ID})
		if err != nil || len(items) != 1 {
			t.Fatalf("search %q expected 1 product, got %d (err=%v)", query, len(items), err)
		}
	}

	// Update dengan SKU & barcode sama (self excluded)
	updated, err := prodSvc.Update(ctx, prod.ID, ProductInput{
		CategoryID: &cat.ID,
		SKU:        "MNM-001",
		Barcode:    "8991001000011",
		Name:       "Kopi Tubruk",
		Price:      int64Ptr(18000),
		Stock:      int64Ptr(15),
		IsActive:   boolPtr(true),
	})
	if err != nil {
		t.Fatalf("update product failed: %v", err)
	}
	if updated.Name != "Kopi Tubruk" || updated.Price != 18000 || updated.Stock != 15 {
		t.Fatalf("unexpected updated product: %+v", updated)
	}

	// Delete ditolak jika sudah tercatat di transaction_items
	st.txItemRefs[prod.ID] = 2
	err = prodSvc.Delete(ctx, prod.ID)
	var valErr *ValidationError
	if !errors.As(err, &valErr) || valErr.Errors["product"] == "" {
		t.Fatalf("expected delete restriction error when referenced in transaction_items, got %v", err)
	}

	// Delete berhasil bila tidak ada referensi transaksi
	delete(st.txItemRefs, prod.ID)
	if err := prodSvc.Delete(ctx, prod.ID); err != nil {
		t.Fatalf("expected delete success, got %v", err)
	}
}

func TestCatalogPostgresPreset(t *testing.T) {
	st := newCatalogMemState()
	db := openCatalogMemDB(st)
	defer db.Close()

	catSvc := NewCategoryService(db, PostgresCategoryOptions())
	prodSvc := NewProductService(db, PostgresProductOptions())
	ctx := context.Background()

	cat, err := catSvc.Create(ctx, CategoryInput{Name: "Snack"})
	if err != nil {
		t.Fatalf("postgres category create failed: %v", err)
	}
	prod, err := prodSvc.Create(ctx, ProductInput{
		CategoryID: &cat.ID,
		SKU:        "SNK-001",
		Name:       "Keripik",
		Price:      int64Ptr(12000),
		Stock:      int64Ptr(10),
	})
	if err != nil {
		t.Fatalf("postgres product create failed: %v", err)
	}
	if prod.ID <= 0 || prod.Category == nil || prod.Category.Slug != "snack" {
		t.Fatalf("unexpected postgres product result: %+v", prod)
	}
}
