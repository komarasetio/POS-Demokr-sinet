package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"pos/services"
)

const maxJSONBodyBytes = 1 << 20 // 1 MB

// InertiaPagePayload merepresentasikan struktur respons halaman Inertia standar.
type InertiaPagePayload struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props"`
	URL       string         `json:"url"`
	Version   string         `json:"version"`
}

// APIErrorResponse merepresentasikan struktur respons error yang kompatibel dengan Inertia.
type APIErrorResponse struct {
	Message string            `json:"message"`
	Errors  map[string]string `json:"errors"`
}

func isInertiaHeader(r *http.Request) bool {
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Inertia")), "true")
}

func writeJSONResponse(w http.ResponseWriter, r *http.Request, status int, payload any) {
	w.Header().Set("Vary", "X-Inertia")
	if isInertiaHeader(r) {
		w.Header().Set("X-Inertia", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, r *http.Request, status int, message string, fieldErrors map[string]string) {
	if fieldErrors == nil {
		fieldErrors = map[string]string{}
	}
	writeJSONResponse(w, r, status, APIErrorResponse{
		Message: message,
		Errors:  fieldErrors,
	})
}

func wantsHTML(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}

func writeInertiaOrJSON(
	w http.ResponseWriter,
	r *http.Request,
	status int,
	component string,
	props map[string]any,
	renderHTML func(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error,
) {
	if _, hasErrors := props["errors"]; !hasErrors {
		props["errors"] = map[string]string{}
	}
	if user := AuthUserFromContext(r.Context()); user != nil {
		if _, hasUser := props["auth_user"]; !hasUser {
			props["auth_user"] = user
		}
	}
	page := InertiaPagePayload{
		Component: component,
		Props:     props,
		URL:       r.URL.RequestURI(),
		Version:   "",
	}
	if isInertiaHeader(r) {
		writeJSONResponse(w, r, status, page)
		return
	}
	if renderHTML != nil && wantsHTML(r) {
		if err := renderHTML(w, r, page); err == nil {
			return
		}
		writeAPIError(w, r, http.StatusInternalServerError, "Gagal memuat tampilan aplikasi. Pastikan aset frontend sudah dibuild.", nil)
		return
	}
	writeJSONResponse(w, r, status, props)
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil {
		return services.NewValidationError("Payload wajib dikirim.", map[string]string{
			"body": "Body request tidak boleh kosong.",
		})
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return services.NewValidationError("Ukuran payload terlalu besar.", map[string]string{
				"body": "Ukuran body request melebihi batas maksimal 1 MB.",
			})
		}
		if errors.Is(err, io.EOF) {
			return services.NewValidationError("Payload wajib dikirim.", map[string]string{
				"body": "Body JSON tidak boleh kosong.",
			})
		}

		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			field := typeErr.Field
			if field == "" {
				field = "body"
			}
			return services.NewValidationError("Tipe data input tidak valid.", map[string]string{
				field: fmt.Sprintf("Field '%s' memiliki tipe data yang tidak sesuai.", field),
			})
		}

		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			return services.NewValidationError("Terdapat field yang tidak dikenali.", map[string]string{
				field: fmt.Sprintf("Field '%s' tidak didukung.", field),
			})
		}

		return services.NewValidationError("Format JSON tidak valid.", map[string]string{
			"body": "Pastikan payload dikirim dalam format JSON yang valid.",
		})
	}

	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return services.NewValidationError("Format JSON tidak valid.", map[string]string{
			"body": "Payload hanya boleh berisi satu objek JSON.",
		})
	}

	return nil
}

func parsePathID(r *http.Request, name string) (int64, error) {
	raw := strings.TrimSpace(r.PathValue(name))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, services.NewValidationError("ID tidak valid.", map[string]string{
			name: "ID harus berupa angka bulat positif.",
		})
	}
	return id, nil
}

func parseOptionalBoolQuery(raw string) (*bool, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" || trimmed == "all" {
		return nil, nil
	}
	switch trimmed {
	case "true", "1", "yes", "active":
		v := true
		return &v, nil
	case "false", "0", "no", "inactive":
		v := false
		return &v, nil
	default:
		return nil, services.NewValidationError("Filter status tidak valid.", map[string]string{
			"is_active": "Gunakan nilai true, false, atau kosong.",
		})
	}
}

func parseOptionalInt64Query(raw, field string) (*int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	val, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || val <= 0 {
		return nil, services.NewValidationError("Filter tidak valid.", map[string]string{
			field: fmt.Sprintf("Parameter '%s' harus berupa angka bulat positif.", field),
		})
	}
	return &val, nil
}
