package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"pos/handlers"
)

type stubSessionVerifier struct {
	fn func(ctx context.Context, r *http.Request) (*handlers.AuthUser, error)
}

func (s *stubSessionVerifier) Verify(ctx context.Context, r *http.Request) (*handlers.AuthUser, error) {
	return s.fn(ctx, r)
}

func TestLoginPageAndAuthMiddleware(t *testing.T) {
	t.Run("GET /login renders Auth/Login when unauthenticated", func(t *testing.T) {
		authHandler := handlers.NewAuthHandler(&stubSessionVerifier{
			fn: func(context.Context, *http.Request) (*handlers.AuthUser, error) {
				return nil, nil
			},
		}, handlers.AuthHandlerOptions{StoreName: "Kedai POS"})

		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		req.Header.Set("X-Inertia", "true")
		rec := httptest.NewRecorder()

		authHandler.LoginPage(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var page handlers.InertiaPagePayload
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("invalid inertia payload: %v", err)
		}
		if page.Component != "Auth/Login" {
			t.Fatalf("expected Auth/Login, got %q", page.Component)
		}
	})

	t.Run("GET /login redirects to /pos when already logged in", func(t *testing.T) {
		authHandler := handlers.NewAuthHandler(&stubSessionVerifier{
			fn: func(context.Context, *http.Request) (*handlers.AuthUser, error) {
				return &handlers.AuthUser{ID: "u1", Name: "Kasir", Email: "kasir@pos.local"}, nil
			},
		})

		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		rec := httptest.NewRecorder()
		authHandler.LoginPage(rec, req)

		if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/pos" {
			t.Fatalf("expected 302 redirect to /pos, got %d (%q)", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("RequireAuth redirects browser GET, sends 409 X-Inertia-Location, and 401 JSON", func(t *testing.T) {
		authHandler := handlers.NewAuthHandler(&stubSessionVerifier{
			fn: func(context.Context, *http.Request) (*handlers.AuthUser, error) {
				return nil, nil
			},
		})
		protected := authHandler.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		// Browser HTML GET
		reqHTML := httptest.NewRequest(http.MethodGet, "/pos", nil)
		reqHTML.Header.Set("Accept", "text/html")
		recHTML := httptest.NewRecorder()
		protected(recHTML, reqHTML)
		if recHTML.Code != http.StatusFound || recHTML.Header().Get("Location") != "/login" {
			t.Fatalf("expected 302 to /login, got %d (%q)", recHTML.Code, recHTML.Header().Get("Location"))
		}

		// Inertia GET
		reqInertia := httptest.NewRequest(http.MethodGet, "/pos", nil)
		reqInertia.Header.Set("X-Inertia", "true")
		recInertia := httptest.NewRecorder()
		protected(recInertia, reqInertia)
		if recInertia.Code != http.StatusConflict || recInertia.Header().Get("X-Inertia-Location") != "/login" {
			t.Fatalf("expected 409 X-Inertia-Location /login, got %d (%q)", recInertia.Code, recInertia.Header().Get("X-Inertia-Location"))
		}

		// API POST
		reqPOST := httptest.NewRequest(http.MethodPost, "/pos/checkout", nil)
		recPOST := httptest.NewRecorder()
		protected(recPOST, reqPOST)
		if recPOST.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauthenticated POST, got %d", recPOST.Code)
		}
	})

	t.Run("RequireAuth allows authenticated user and sets context", func(t *testing.T) {
		authHandler := handlers.NewAuthHandler(&stubSessionVerifier{
			fn: func(context.Context, *http.Request) (*handlers.AuthUser, error) {
				return &handlers.AuthUser{ID: "u1", Name: "Budi", Email: "budi@pos.local"}, nil
			},
		})
		var gotUser *handlers.AuthUser
		protected := authHandler.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
			gotUser = handlers.AuthUserFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/pos", nil)
		rec := httptest.NewRecorder()
		protected(rec, req)

		if rec.Code != http.StatusOK || gotUser == nil || gotUser.Email != "budi@pos.local" {
			t.Fatalf("expected authenticated pass-through, got code=%d user=%+v", rec.Code, gotUser)
		}
	})

	t.Run("RequireAuth returns 503 when Better Auth unreachable", func(t *testing.T) {
		authHandler := handlers.NewAuthHandler(&stubSessionVerifier{
			fn: func(context.Context, *http.Request) (*handlers.AuthUser, error) {
				return nil, errors.New("connection refused")
			},
		})
		protected := authHandler.RequireAuth(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/pos", nil)
		rec := httptest.NewRecorder()
		protected(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})

	t.Run("RequireRole enforces admin, input_barang, and kasir permissions", func(t *testing.T) {
		makeHandler := func(role string, allowed ...string) http.HandlerFunc {
			authHandler := handlers.NewAuthHandler(&stubSessionVerifier{
				fn: func(context.Context, *http.Request) (*handlers.AuthUser, error) {
					return &handlers.AuthUser{ID: "u1", Name: "User", Email: "u@pos.local", Role: role}, nil
				},
			})
			return authHandler.RequireRole(allowed...)(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})
		}

		// input_barang ditolak di /pos (403)
		reqForbidden := httptest.NewRequest(http.MethodGet, "/pos", nil)
		reqForbidden.Header.Set("X-Inertia", "true")
		recForbidden := httptest.NewRecorder()
		makeHandler(handlers.RoleInputBarang, handlers.RoleAdmin, handlers.RoleKasir)(recForbidden, reqForbidden)
		if recForbidden.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for input_barang on /pos, got %d", recForbidden.Code)
		}

		// kasir ditolak di /products (403)
		reqKasirProd := httptest.NewRequest(http.MethodPost, "/products", nil)
		recKasirProd := httptest.NewRecorder()
		makeHandler(handlers.RoleKasir, handlers.RoleAdmin, handlers.RoleInputBarang)(recKasirProd, reqKasirProd)
		if recKasirProd.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for kasir on /products, got %d", recKasirProd.Code)
		}

		// admin diizinkan di keduanya (200)
		reqAdmin := httptest.NewRequest(http.MethodGet, "/products", nil)
		recAdmin := httptest.NewRecorder()
		makeHandler(handlers.RoleAdmin, handlers.RoleAdmin, handlers.RoleInputBarang)(recAdmin, reqAdmin)
		if recAdmin.Code != http.StatusOK {
			t.Fatalf("expected 200 for admin on /products, got %d", recAdmin.Code)
		}
	})
}
