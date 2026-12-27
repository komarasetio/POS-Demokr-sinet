package seeders

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pos/services"
)

// UserSeed mendefinisikan akun demo bawaan untuk 3 role POS.
type UserSeed struct {
	Name     string
	Email    string
	Password string
	Role     string
}

// DefaultUsers mengembalikan 3 akun demo sesuai hak akses (Admin, Tukang Input Barang, Petugas Kasir).
func DefaultUsers() []UserSeed {
	return []UserSeed{
		{Name: "Admin Toko", Email: "admin@pos.local", Password: "admin12345", Role: services.RoleAdmin},
		{Name: "Tukang Input Barang", Email: "barang@pos.local", Password: "barang12345", Role: services.RoleInputBarang},
		{Name: "Petugas Kasir", Email: "kasir@pos.local", Password: "kasir12345", Role: services.RoleKasir},
	}
}

// SeedUsers menanamkan akun demo secara idempoten ke tabel users.
func SeedUsers(ctx context.Context, db *sql.DB, style services.PlaceholderStyle) error {
	if db == nil {
		return errors.New("koneksi database belum diinisialisasi")
	}

	now := time.Now().UTC()
	for _, u := range DefaultUsers() {
		var existingID int64
		err := db.QueryRowContext(
			ctx,
			rebind("SELECT id FROM users WHERE LOWER(email) = LOWER(?)", style),
			u.Email,
		).Scan(&existingID)
		if err == nil {
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("gagal memeriksa user demo %q: %w", u.Email, err)
		}

		hashBytes, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("gagal hash password user demo %q: %w", u.Email, err)
		}

		insertQuery := rebind(
			`INSERT INTO users (name, email, password_hash, role, is_active, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			style,
		)
		if _, err := db.ExecContext(ctx, insertQuery, u.Name, u.Email, string(hashBytes), u.Role, true, now, now); err != nil {
			return fmt.Errorf("gagal seed user demo %q: %w", u.Email, err)
		}
	}
	return nil
}
