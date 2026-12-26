package services

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// flexTime mengimplementasikan sql.Scanner agar kompatibel dengan time.Time (PostgreSQL)
// sekaligus string/[]byte (SQLite TEXT, termasuk format time.String(), RFC3339, dan SQLite datetime).
type flexTime struct {
	Time time.Time
}

var flexTimeLayouts = []string{
	"2006-01-02 15:04:05.999999999 -0700 MST",
	"2006-01-02 15:04:05.999999999 -0700 -0700",
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
}

func (ft *flexTime) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		ft.Time = time.Time{}
		return nil
	case time.Time:
		ft.Time = v
		return nil
	case string:
		return ft.parse(v)
	case []byte:
		return ft.parse(string(v))
	default:
		return fmt.Errorf("tidak dapat mengonversi tipe waktu %T", src)
	}
}

func (ft *flexTime) parse(raw string) error {
	s := strings.TrimSpace(raw)
	if s == "" {
		ft.Time = time.Time{}
		return nil
	}
	// Hapus suffix monotonic clock Go (" m=+0.123456") jika ada.
	if idx := strings.Index(s, " m="); idx != -1 {
		s = s[:idx]
	}
	for _, layout := range flexTimeLayouts {
		if parsed, err := time.Parse(layout, s); err == nil {
			ft.Time = parsed
			return nil
		}
	}
	return fmt.Errorf("format waktu tidak dikenali: %q", raw)
}

// ErrNotFound menandakan record yang diminta tidak ditemukan di database.
var ErrNotFound = errors.New("data tidak ditemukan")

func rebindQuery(query string, style PlaceholderStyle) string {
	if style != PlaceholderDollar {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	param := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(param))
			param++
			continue
		}
		b.WriteByte(query[i])
	}
	return b.String()
}

func boolValue(ptr *bool, fallback bool) bool {
	if ptr == nil {
		return fallback
	}
	return *ptr
}

func slugify(input string) string {
	var b strings.Builder
	lower := strings.ToLower(strings.TrimSpace(input))
	prevDash := true
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' {
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func isValidSlug(slug string) bool {
	if slug == "" || strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") {
		return false
	}
	prevDash := false
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			prevDash = false
			continue
		}
		if r == '-' && !prevDash {
			prevDash = true
			continue
		}
		return false
	}
	return true
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint failed") ||
		strings.Contains(msg, "duplicate key value") ||
		strings.Contains(msg, "sqlstate 23505")
}

func isForeignKeyViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "foreign key constraint failed") ||
		strings.Contains(msg, "violates foreign key constraint") ||
		strings.Contains(msg, "sqlstate 23503")
}
