package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"pos/services"
)

func TestSQLiteNativeAuthLifecycle(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "pos_auth.sqlite")
	db, err := OpenAndMigrateSQLite(ctx, dbPath, filepath.Join("migrations", "sqlite"))
	if err != nil {
		t.Fatalf("OpenAndMigrateSQLite failed: %v", err)
	}
	defer db.Close()

	now := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	authSvc := services.NewAuthService(db, services.AuthServiceOptions{
		Placeholder: services.PlaceholderQuestion,
		SessionTTL:  2 * time.Hour,
		Now:         func() time.Time { return now },
	})

	// 1. Login dengan akun demo yang di-seed otomatis
	demoRes, err := authSvc.Login(ctx, services.LoginInput{
		Email:    "admin@pos.local",
		Password: "admin12345",
	})
	if err != nil {
		t.Fatalf("demo admin login failed: %v", err)
	}
	if demoRes.User.Role != services.RoleAdmin || demoRes.Token == "" {
		t.Fatalf("unexpected demo login result: %+v", demoRes)
	}

	// 2. VerifySession berhasil sebelum kedaluwarsa
	verified, err := authSvc.VerifySession(ctx, demoRes.Token)
	if err != nil || verified == nil || verified.Email != "admin@pos.local" {
		t.Fatalf("expected valid session, got user=%+v err=%v", verified, err)
	}

	// 3. Register akun baru & tolak email duplikat
	regRes, err := authSvc.Register(ctx, services.RegisterInput{
		Name:     "Kasir Baru",
		Email:    "baru@pos.local",
		Password: "password123",
		Role:     services.RoleInputBarang,
	})
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	if regRes.User.Role != services.RoleInputBarang {
		t.Fatalf("expected role input_barang, got %q", regRes.User.Role)
	}

	_, err = authSvc.Register(ctx, services.RegisterInput{
		Name:     "Duplikat",
		Email:    "BARU@pos.local",
		Password: "password123",
	})
	var valErr *services.ValidationError
	if !errors.As(err, &valErr) || valErr.Errors["email"] == "" {
		t.Fatalf("expected duplicate email error, got %v", err)
	}

	// 4. Password salah ditolak
	_, err = authSvc.Login(ctx, services.LoginInput{
		Email:    "baru@pos.local",
		Password: "wrongpassword",
	})
	if !errors.As(err, &valErr) {
		t.Fatalf("expected ValidationError for wrong password, got %v", err)
	}

	// 5. Logout menghapus session
	if err := authSvc.Logout(ctx, regRes.Token); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	afterLogout, err := authSvc.VerifySession(ctx, regRes.Token)
	if err != nil || afterLogout != nil {
		t.Fatalf("expected nil session after logout, got user=%+v err=%v", afterLogout, err)
	}

	// 6. Session kedaluwarsa otomatis ditolak
	now = now.Add(3 * time.Hour)
	expiredUser, err := authSvc.VerifySession(ctx, demoRes.Token)
	if err != nil || expiredUser != nil {
		t.Fatalf("expected expired session rejected, got user=%+v err=%v", expiredUser, err)
	}
}
