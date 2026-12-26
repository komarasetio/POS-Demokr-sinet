package handlers

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// InertiaHTMLRenderer merender shell HTML awal Inertia menggunakan manifest hasil build Vite.
type InertiaHTMLRenderer struct {
	ManifestPath string
	Entry        string
	Title        string
}

type viteManifestEntry struct {
	File string   `json:"file"`
	CSS  []string `json:"css"`
}

// Render mengembalikan fungsi renderer halaman HTML Inertia untuk CatalogHandlerOptions.
func (ir *InertiaHTMLRenderer) Render(w http.ResponseWriter, r *http.Request, page InertiaPagePayload) error {
	manifestBytes, err := os.ReadFile(ir.ManifestPath)
	if err != nil {
		return fmt.Errorf("gagal membaca manifest Vite %q (jalankan npm run build): %w", ir.ManifestPath, err)
	}

	var manifest map[string]viteManifestEntry
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return fmt.Errorf("manifest Vite tidak valid: %w", err)
	}

	entryName := ir.Entry
	if entryName == "" {
		entryName = "resources/js/app.tsx"
	}
	entry, ok := manifest[entryName]
	if !ok {
		return fmt.Errorf("entry Vite %q tidak ditemukan di manifest", entryName)
	}

	pageJSON, err := json.Marshal(page)
	if err != nil {
		return fmt.Errorf("gagal melakukan encode props Inertia: %w", err)
	}

	title := ir.Title
	if title == "" {
		title = "POS"
	}

	var cssTags strings.Builder
	for _, cssFile := range entry.CSS {
		cssTags.WriteString(fmt.Sprintf(`<link rel="stylesheet" href="/build/%s">`, html.EscapeString(filepath.ToSlash(cssFile))))
	}

	doc := fmt.Sprintf(`<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>%s</title>
  %s
</head>
<body>
  <div id="app" data-page="%s"></div>
  <script type="module" src="/build/%s"></script>
</body>
</html>`,
		html.EscapeString(title),
		cssTags.String(),
		html.EscapeString(string(pageJSON)),
		html.EscapeString(filepath.ToSlash(entry.File)),
	)

	w.Header().Set("Vary", "X-Inertia")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, err = w.Write([]byte(doc))
	return err
}
