package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pos/models"
)

const (
	RoleAdmin       = "admin"
	RoleInputBarang = "input_barang"
	RoleKasir       = "kasir"

	DefaultSessionTTL = 7 * 24 * time.Hour
)

// AuthServiceOptions menyimpan opsi database-agnostic untuk AuthService.
type AuthServiceOptions struct {
	Placeholder    PlaceholderStyle
	UseReturningID bool
	SessionTTL     time.Duration
	Now            func() time.Time
}

// SQLiteAuthOptions mengembalikan preset default untuk SQLite lokal.
func SQLiteAuthOptions() AuthServiceOptions {
	return AuthServiceOptions{
		Placeholder:    PlaceholderQuestion,
		UseReturningID: false,
		SessionTTL:     DefaultSessionTTL,
	}
}

// PostgresAuthOptions mengembalikan preset default untuk PostgreSQL produksi.
func PostgresAuthOptions() AuthServiceOptions {
	return AuthServiceOptions{
		Placeholder:    PlaceholderDollar,
		UseReturningID: true,
		SessionTTL:     DefaultSessionTTL,
	}
}

// RegisterInput merepresentasikan payload pendaftaran akun baru.
type RegisterInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role,omitempty"`
}

// LoginInput merepresentasikan payload login email & kata sandi.
type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// AuthSessionResult dikembalikan setelah login atau registrasi berhasil.
type AuthSessionResult struct {
	User      *models.User
	Token     string
	ExpiresAt time.Time
}

// AuthService mengelola registrasi, login bcrypt, dan verifikasi session database-agnostic.
type AuthService struct {
	db   *sql.DB
	opts AuthServiceOptions
}

// NewAuthService membuat instance AuthService baru.
func NewAuthService(db *sql.DB, opts ...AuthServiceOptions) *AuthService {
	cfg := SQLiteAuthOptions()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = DefaultSessionTTL
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &AuthService{db: db, opts: cfg}
}

// Register memvalidasi input, meng-hash password dengan bcrypt, menyimpan user, dan membuat session.
func (s *AuthService) Register(ctx context.Context, input RegisterInput) (*AuthSessionResult, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	name, email, role, err := validateRegisterInput(input)
	if err != nil {
		return nil, err
	}

	var existingCount int64
	checkQuery := rebindQuery("SELECT COUNT(1) FROM users WHERE LOWER(email) = LOWER(?)", s.opts.Placeholder)
	if err := s.db.QueryRowContext(ctx, checkQuery, email).Scan(&existingCount); err != nil {
		return nil, fmt.Errorf("gagal memeriksa email: %w", err)
	}
	if existingCount > 0 {
		return nil, NewValidationError("Pendaftaran gagal.", map[string]string{
			"email": "Email sudah terdaftar.",
		})
	}

	hashBytes, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("gagal mengenkripsi kata sandi: %w", err)
	}

	now := s.opts.Now().UTC()
	user := &models.User{
		Name:         name,
		Email:        email,
		PasswordHash: string(hashBytes),
		Role:         role,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	insertQuery := `INSERT INTO users (name, email, password_hash, role, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`
	args := []any{user.Name, user.Email, user.PasswordHash, user.Role, user.IsActive, user.CreatedAt, user.UpdatedAt}

	if s.opts.UseReturningID {
		err = s.db.QueryRowContext(ctx, rebindQuery(insertQuery+" RETURNING id", s.opts.Placeholder), args...).Scan(&user.ID)
	} else {
		var res sql.Result
		res, err = s.db.ExecContext(ctx, rebindQuery(insertQuery, s.opts.Placeholder), args...)
		if err == nil {
			user.ID, err = res.LastInsertId()
		}
	}
	if err != nil {
		if isUniqueViolation(err) {
			return nil, NewValidationError("Pendaftaran gagal.", map[string]string{
				"email": "Email sudah terdaftar.",
			})
		}
		return nil, fmt.Errorf("gagal menyimpan user baru: %w", err)
	}

	token, expiresAt, err := s.createSession(ctx, user.ID, now)
	if err != nil {
		return nil, err
	}

	return &AuthSessionResult{
		User:      user,
		Token:     token,
		ExpiresAt: expiresAt,
	}, nil
}

// Login memverifikasi email & kata sandi bcrypt lalu membuat session baru.
func (s *AuthService) Login(ctx context.Context, input LoginInput) (*AuthSessionResult, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" || input.Password == "" {
		fieldErrors := make(map[string]string)
		if email == "" {
			fieldErrors["email"] = "Email wajib diisi."
		}
		if input.Password == "" {
			fieldErrors["password"] = "Kata sandi wajib diisi."
		}
		return nil, NewValidationError("Email dan kata sandi wajib diisi.", fieldErrors)
	}

	query := rebindQuery(
		`SELECT id, name, email, password_hash, role, is_active, created_at, updated_at
		 FROM users WHERE LOWER(email) = LOWER(?)`,
		s.opts.Placeholder,
	)

	var u models.User
	var createdAt, updatedAt flexTime
	err := s.db.QueryRowContext(ctx, query, email).Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.IsActive, &createdAt, &updatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, NewValidationError("Email atau kata sandi salah.", map[string]string{
				"email": "Email atau kata sandi salah.",
			})
		}
		return nil, fmt.Errorf("gagal memuat akun: %w", err)
	}
	u.CreatedAt = createdAt.Time
	u.UpdatedAt = updatedAt.Time

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(input.Password)); err != nil {
		return nil, NewValidationError("Email atau kata sandi salah.", map[string]string{
			"email": "Email atau kata sandi salah.",
		})
	}
	if !u.IsActive {
		return nil, NewValidationError("Akun Anda sedang dinonaktifkan.", map[string]string{
			"email": "Akun sedang nonaktif.",
		})
	}

	now := s.opts.Now().UTC()
	token, expiresAt, err := s.createSession(ctx, u.ID, now)
	if err != nil {
		return nil, err
	}

	return &AuthSessionResult{
		User:      &u,
		Token:     token,
		ExpiresAt: expiresAt,
	}, nil
}

// VerifySession memeriksa cookie session mentah terhadap tabel sessions & users.
func (s *AuthService) VerifySession(ctx context.Context, rawToken string) (*models.User, error) {
	if s.db == nil {
		return nil, errors.New("koneksi database belum diinisialisasi")
	}

	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return nil, nil
	}

	tokenHash := hashSessionToken(trimmed)
	query := rebindQuery(
		`SELECT u.id, u.name, u.email, u.role, u.is_active, s.expires_at
		 FROM sessions s
		 INNER JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = ?`,
		s.opts.Placeholder,
	)

	var u models.User
	var expiresAt flexTime
	err := s.db.QueryRowContext(ctx, query, tokenHash).Scan(
		&u.ID, &u.Name, &u.Email, &u.Role, &u.IsActive, &expiresAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("gagal memverifikasi session: %w", err)
	}

	now := s.opts.Now().UTC()
	if !expiresAt.Time.After(now) || !u.IsActive {
		_ = s.Logout(ctx, trimmed)
		return nil, nil
	}

	return &u, nil
}

// Logout menghapus session dari database.
func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if s.db == nil {
		return nil
	}
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return nil
	}
	delQuery := rebindQuery("DELETE FROM sessions WHERE token_hash = ?", s.opts.Placeholder)
	_, err := s.db.ExecContext(ctx, delQuery, hashSessionToken(trimmed))
	return err
}

func (s *AuthService) createSession(ctx context.Context, userID int64, now time.Time) (string, time.Time, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", time.Time{}, fmt.Errorf("gagal membuat token session: %w", err)
	}
	token := hex.EncodeToString(raw[:])
	tokenHash := hashSessionToken(token)
	expiresAt := now.Add(s.opts.SessionTTL)

	query := rebindQuery(
		`INSERT INTO sessions (user_id, token_hash, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		s.opts.Placeholder,
	)
	if _, err := s.db.ExecContext(ctx, query, userID, tokenHash, expiresAt, now); err != nil {
		return "", time.Time{}, fmt.Errorf("gagal menyimpan session: %w", err)
	}
	return token, expiresAt, nil
}

func hashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func validateRegisterInput(input RegisterInput) (name, email, role string, err error) {
	fieldErrors := make(map[string]string)

	name = strings.TrimSpace(input.Name)
	if name == "" {
		fieldErrors["name"] = "Nama lengkap wajib diisi."
	} else if len(name) > 120 {
		fieldErrors["name"] = "Nama lengkap maksimal 120 karakter."
	}

	email = strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" {
		fieldErrors["email"] = "Email wajib diisi."
	} else if addr, parseErr := mail.ParseAddress(email); parseErr != nil || addr.Address != email || !strings.Contains(email, ".") {
		fieldErrors["email"] = "Format email tidak valid."
	} else if len(email) > 180 {
		fieldErrors["email"] = "Email maksimal 180 karakter."
	}

	if len(input.Password) < 8 {
		fieldErrors["password"] = "Kata sandi minimal 8 karakter."
	} else if len(input.Password) > 72 {
		fieldErrors["password"] = "Kata sandi maksimal 72 karakter."
	}

	role = strings.ToLower(strings.TrimSpace(input.Role))
	if role == "" {
		role = RoleKasir
	}
	switch role {
	case RoleAdmin, RoleInputBarang, RoleKasir:
	default:
		fieldErrors["role"] = "Role harus salah satu dari: admin, input_barang, kasir."
	}

	if len(fieldErrors) > 0 {
		return "", "", "", NewValidationError("Data pendaftaran tidak valid.", fieldErrors)
	}
	return name, email, role, nil
}
