package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

// Brand is the optional white-label overlay: <data>/brand/brand.json plus
// logo.svg and theme.css next to it. Without the folder the built-in
// NetWatch name, logo and theme are used.
type Brand struct {
	Name    string `json:"name"`
	Tagline string `json:"tagline"`
}

func loadBrand(dir string) Brand {
	b := Brand{Name: "NetWatch", Tagline: "Network & printer monitoring"}
	if raw, err := os.ReadFile(filepath.Join(dir, "brand.json")); err == nil {
		var o Brand
		if json.Unmarshal(raw, &o) == nil {
			if o.Name != "" {
				b.Name = o.Name
			}
			if o.Tagline != "" {
				b.Tagline = o.Tagline
			}
		}
	}
	return b
}

func (s *Server) brandInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, loadBrand(s.brandDir))
}

// brandFile serves the brand's logo or theme, falling back to the built-in
// logo and an empty stylesheet so pages never see a 404.
func (s *Server) brandFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if name != "logo.svg" && name != "theme.css" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	if s.brandDir != "" {
		if _, err := os.Stat(filepath.Join(s.brandDir, name)); err == nil {
			http.ServeFile(w, r, filepath.Join(s.brandDir, name))
			return
		}
	}
	if name == "logo.svg" {
		w.Header().Set("Content-Type", "image/svg+xml")
		b, _ := static.ReadFile("static/logo.svg")
		_, _ = w.Write(b)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
}
