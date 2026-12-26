package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	RoleAdmin       = "admin"
	RoleInputBarang = "input_barang"
	RoleKasir       = "kasir"
)

type authContextKey struct{}

// AuthUser merepresentasikan user yang terautentikasi dari session Better Auth.
type AuthUser struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	RoleLabel string `json:"role_label,omitempty"`
}

// NormalizeRole menormalkan nilai role dan memakai RoleKasir sebagai default aman.
func NormalizeRole(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case RoleAdmin:
		return RoleAdmin
	case RoleInputBarang:
		return RoleInputBarang
	case RoleKasir:
		return RoleKasir
	default:
		return RoleKasir
	}
}

// RoleLabel mengembalikan label role berbahasa Indonesia.
func RoleLabel(role string) string {
	switch NormalizeRole(role) {
	case RoleAdmin:
		return "Admin"
	case RoleInputBarang:
		return "Tukang Input Barang"
	default:
		return "Petugas Kasir"
	}
}

// DefaultHomePath mengembalikan rute awal sesuai hak akses role.
func DefaultHomePath(role string) string {
	if NormalizeRole(role) == RoleInputBarang {
		return "/products"
	}
	return "/pos"
}

// ContextWithAuthUser menyimpan AuthUser ke dalam context request.
func ContextWithAuthUser(ctx context.Context, user *AuthUser) context.Context {
	return context.WithValue(ctx, authContextKey{}, user)
}

// AuthUserFromContext mengambil AuthUser dari context request (nil bila belum login).
func AuthUserFromContext(ctx context.Context) *AuthUser {
	user, _ := ctx.Value(authContextKey{}).(*AuthUser)
	return user
}

// SessionVerifier memverifikasi session request terhadap layanan Better Auth.
type SessionVerifier interface {
	Verify(ctx context.Context, r *http.Request) (*AuthUser, error)
}

// BetterAuthVerifier memanggil endpoint /api/auth/get-session milik server Better Auth.
type BetterAuthVerifier struct {
	BaseURL string
	Client  *http.Client
}

// NewBetterAuthVerifier membuat instance BetterAuthVerifier baru.
func NewBetterAuthVerifier(baseURL string) *BetterAuthVerifier {
	return &BetterAuthVerifier{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		Client: &http.Client{
			Timeout: 3 * time.Second,
		},
	}
}

type betterAuthSessionPayload struct {
	Session map[string]any `json:"session"`
	User    *AuthUser      `json:"user"`
}

// Verify meneruskan header Cookie ke Better Auth /api/auth/get-session untuk memvalidasi session.
func (v *BetterAuthVerifier) Verify(ctx context.Context, r *http.Request) (*AuthUser, error) {
	cookie := r.Header.Get("Cookie")
	if strings.TrimSpace(cookie) == "" {
		return nil, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.BaseURL+"/api/auth/get-session", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Accept", "application/json")

	client := v.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal menghubungi server Better Auth: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil
	}

	var payload betterAuthSessionPayload
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("respons session Better Auth tidak valid: %w", err)
	}
	if payload.Session == nil || payload.User == nil || payload.User.ID == "" {
		return nil, nil
	}
	payload.User.Role = NormalizeRole(payload.User.Role)
	payload.User.RoleLabel = RoleLabel(payload.User.Role)
	return payload.User, nil
}

// AuthHandlerOptions menyimpan konfigurasi untuk AuthHandler.
type AuthHandlerOptions struct {
	StoreName  string
	RenderHTML func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error
	LogError   func(err error)
}

// AuthHandler menangani halaman login serta middleware proteksi route & role.
type AuthHandler struct {
	verifier SessionVerifier
	opts     AuthHandlerOptions
}

// NewAuthHandler membuat instance AuthHandler baru.
func NewAuthHandler(verifier SessionVerifier, opts ...AuthHandlerOptions) *AuthHandler {
	var cfg AuthHandlerOptions
	if len(opts) > 0 {
		cfg = opts[0]
	}
	if strings.TrimSpace(cfg.StoreName) == "" {
		cfg.StoreName = "Toko Demokr@sinet"
	}
	return &AuthHandler{verifier: verifier, opts: cfg}
}

// LoginPage menangani GET /login. Jika sudah login, arahkan ke beranda sesuai role.
func (h *AuthHandler) LoginPage(w http.ResponseWriter, r *http.Request) {
	if h.verifier != nil {
		if user, err := h.verifier.Verify(r.Context(), r); err == nil && user != nil {
			http.Redirect(w, r, DefaultHomePath(user.Role), http.StatusFound)
			return
		}
	}

	writeInertiaOrJSON(w, r, http.StatusOK, "Auth/Login", map[string]any{
		"store_name": h.opts.StoreName,
	}, h.opts.RenderHTML)
}

// RequireAuth melindungi handler agar hanya dapat diakses oleh user dengan session valid.
func (h *AuthHandler) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return h.RequireRole()(next)
}

// RequireRole melindungi handler agar hanya dapat diakses oleh role tertentu.
// Jika allowedRoles kosong, semua role yang terautentikasi diizinkan.
func (h *AuthHandler) RequireRole(allowedRoles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if h.verifier == nil {
				h.logError(errors.New("session verifier nil pada AuthHandler"))
				writeAPIError(w, r, http.StatusServiceUnavailable, "Layanan autentikasi belum tersedia.", nil)
				return
			}

			user, err := h.verifier.Verify(r.Context(), r)
			if err != nil {
				h.logError(err)
				writeAPIError(w, r, http.StatusServiceUnavailable, "Layanan autentikasi sedang tidak tersedia. Pastikan server Better Auth berjalan.", nil)
				return
			}

			if user == nil {
				if isInertiaHeader(r) && r.Method == http.MethodGet {
					w.Header().Set("X-Inertia-Location", "/login")
					w.WriteHeader(http.StatusConflict)
					return
				}
				if wantsHTML(r) && r.Method == http.MethodGet {
					http.Redirect(w, r, "/login", http.StatusFound)
					return
				}
				writeAPIError(w, r, http.StatusUnauthorized, "Silakan login terlebih dahulu.", nil)
				return
			}

			user.Role = NormalizeRole(user.Role)
			user.RoleLabel = RoleLabel(user.Role)
			ctx := ContextWithAuthUser(r.Context(), user)
			rWithUser := r.WithContext(ctx)

			if len(allowedRoles) > 0 && !slices.Contains(allowedRoles, user.Role) {
				if r.Method == http.MethodGet && (isInertiaHeader(r) || wantsHTML(r)) {
					requiredLabels := make([]string, 0, len(allowedRoles))
					for _, role := range allowedRoles {
						requiredLabels = append(requiredLabels, RoleLabel(role))
					}
					writeInertiaOrJSON(w, rWithUser, http.StatusForbidden, "Auth/Forbidden", map[string]any{
						"store_name":     h.opts.StoreName,
						"home_path":      DefaultHomePath(user.Role),
						"required_roles": requiredLabels,
					}, h.opts.RenderHTML)
					return
				}
				writeAPIError(w, rWithUser, http.StatusForbidden, "Anda tidak memiliki hak akses untuk fitur ini.", nil)
				return
			}

			next(w, rWithUser)
		}
	}
}

func (h *AuthHandler) logError(err error) {
	if h.opts.LogError != nil {
		h.opts.LogError(err)
	}
}

// NewBetterAuthProxy meneruskan request /api/auth/* ke server Better Auth Node.js.
func NewBetterAuthProxy(targetURL string, logErr func(error)) (http.Handler, error) {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(targetURL), "/"))
	if err != nil {
		return nil, fmt.Errorf("URL Better Auth tidak valid: %w", err)
	}

	proxy := httputil.NewSingleHostReverseProxy(parsed)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, proxyErr error) {
		if logErr != nil {
			logErr(proxyErr)
		}
		writeAPIError(w, r, http.StatusBadGateway, "Server autentikasi Better Auth tidak dapat dijangkau.", nil)
	}
	return proxy, nil
}
