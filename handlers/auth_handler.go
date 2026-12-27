package handlers

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"pos/services"
)

const (
	RoleAdmin       = services.RoleAdmin
	RoleInputBarang = services.RoleInputBarang
	RoleKasir       = services.RoleKasir

	SessionCookieName = "pos_session"
)

type authContextKey struct{}

// AuthUser merepresentasikan user yang terautentikasi dari session Go native.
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

// SessionVerifier memverifikasi session request.
type SessionVerifier interface {
	Verify(ctx context.Context, r *http.Request) (*AuthUser, error)
}

// AuthStore mendefinisikan kontrak service autentikasi native Go.
type AuthStore interface {
	Login(ctx context.Context, input services.LoginInput) (*services.AuthSessionResult, error)
	Register(ctx context.Context, input services.RegisterInput) (*services.AuthSessionResult, error)
	VerifySession(ctx context.Context, rawToken string) (*services.AuthSessionResult, error)
	Logout(ctx context.Context, rawToken string) error
}

// NativeSessionVerifier memvalidasi cookie pos_session langsung ke services.AuthService.
type NativeSessionVerifier struct {
	authService *services.AuthService
}

// NewNativeSessionVerifier membuat SessionVerifier berbasis database lokal Go.
func NewNativeSessionVerifier(authService *services.AuthService) *NativeSessionVerifier {
	return &NativeSessionVerifier{authService: authService}
}

// Verify membaca cookie pos_session dan memvalidasinya terhadap database.
func (v *NativeSessionVerifier) Verify(ctx context.Context, r *http.Request) (*AuthUser, error) {
	if v.authService == nil {
		return nil, errors.New("auth service belum diinisialisasi")
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return nil, nil
	}
	u, err := v.authService.VerifySession(ctx, cookie.Value)
	if err != nil || u == nil {
		return nil, err
	}
	role := NormalizeRole(u.Role)
	return &AuthUser{
		ID:        strconv.FormatInt(u.ID, 10),
		Name:      u.Name,
		Email:     u.Email,
		Role:      role,
		RoleLabel: RoleLabel(role),
	}, nil
}

// AuthHandlerOptions menyimpan konfigurasi untuk AuthHandler.
type AuthHandlerOptions struct {
	AuthService *services.AuthService
	StoreName   string
	RenderHTML  func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error
	LogError    func(err error)
}

// AuthHandler menangani halaman login, login/register/logout, serta middleware RBAC.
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

// Login menangani POST /login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if h.opts.AuthService == nil {
		h.logError(errors.New("auth service nil pada AuthHandler.Login"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan autentikasi belum tersedia.", nil)
		return
	}

	var input services.LoginInput
	if err := decodeStrictJSON(w, r, &input); err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
			return
		}
		writeAPIError(w, r, http.StatusUnprocessableEntity, "Format login tidak valid.", map[string]string{"body": "Body JSON tidak valid."})
		return
	}

	result, err := h.opts.AuthService.Login(r.Context(), input)
	if err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			writeAPIError(w, r, http.StatusUnauthorized, valErr.Message, valErr.Errors)
			return
		}
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Terjadi kesalahan saat memproses login.", nil)
		return
	}

	setSessionCookie(w, r, result.Token, result.ExpiresAt)
	role := NormalizeRole(result.User.Role)
	writeJSONResponse(w, r, http.StatusOK, map[string]any{
		"message":     "Login berhasil.",
		"redirect_to": DefaultHomePath(role),
		"user": AuthUser{
			ID:        strconv.FormatInt(result.User.ID, 10),
			Name:      result.User.Name,
			Email:     result.User.Email,
			Role:      role,
			RoleLabel: RoleLabel(role),
		},
		"errors": map[string]string{},
	})
}

// Register menangani POST /register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if h.opts.AuthService == nil {
		h.logError(errors.New("auth service nil pada AuthHandler.Register"))
		writeAPIError(w, r, http.StatusInternalServerError, "Layanan autentikasi belum tersedia.", nil)
		return
	}

	var input services.RegisterInput
	if err := decodeStrictJSON(w, r, &input); err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
			return
		}
		writeAPIError(w, r, http.StatusUnprocessableEntity, "Format pendaftaran tidak valid.", map[string]string{"body": "Body JSON tidak valid."})
		return
	}

	result, err := h.opts.AuthService.Register(r.Context(), input)
	if err != nil {
		var valErr *services.ValidationError
		if errors.As(err, &valErr) {
			writeAPIError(w, r, http.StatusUnprocessableEntity, valErr.Message, valErr.Errors)
			return
		}
		h.logError(err)
		writeAPIError(w, r, http.StatusInternalServerError, "Terjadi kesalahan saat mendaftarkan akun.", nil)
		return
	}

	setSessionCookie(w, r, result.Token, result.ExpiresAt)
	role := NormalizeRole(result.User.Role)
	writeJSONResponse(w, r, http.StatusCreated, map[string]any{
		"message":     "Pendaftaran berhasil.",
		"redirect_to": DefaultHomePath(role),
		"user": AuthUser{
			ID:        strconv.FormatInt(result.User.ID, 10),
			Name:      result.User.Name,
			Email:     result.User.Email,
			Role:      role,
			RoleLabel: RoleLabel(role),
		},
		"errors": map[string]string{},
	})
}

// Logout menangani POST /logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && h.opts.AuthService != nil {
		_ = h.opts.AuthService.Logout(r.Context(), cookie.Value)
	}
	clearSessionCookie(w, r)
	writeJSONResponse(w, r, http.StatusOK, map[string]any{
		"message":     "Berhasil keluar.",
		"redirect_to": "/login",
		"errors":      map[string]string{},
	})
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
				writeAPIError(w, r, http.StatusServiceUnavailable, "Gagal memverifikasi sesi login.", nil)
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

func isHTTPSRequest(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPSRequest(r),
	})
}
