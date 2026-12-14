// Package web serves the REST API and the embedded single-page UI.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/soimthe1/netwatch/internal/engine"
	"github.com/soimthe1/netwatch/internal/store"
)

//go:embed static
var static embed.FS

const (
	maxBodyBytes = 1 << 20
	jsonType     = "application/json"
)

// Server has no login: anyone who can reach the port can use NetWatch.
// main.go therefore listens on 127.0.0.1 unless -addr says otherwise.
type Server struct {
	eng      *engine.Engine
	st       *store.Store
	brandDir string // optional white-label folder (brand.json, logo.svg, theme.css)
}

func New(eng *engine.Engine, brandDir string) *Server {
	return &Server{eng: eng, st: eng.Store(), brandDir: brandDir}
}

// Handler builds the full route table.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(static, "static")
	files := http.FileServerFS(sub)
	mux.Handle("GET /static/", http.StripPrefix("/static/", files))
	mux.HandleFunc("GET /brand/{file}", s.brandFile)
	mux.HandleFunc("GET /api/brand", s.brandInfo)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, sub, "index.html")
	})

	route := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.guard(h)) }
	route("GET /api/summary", s.summary)
	route("GET /api/devices", s.listDevices)
	route("POST /api/devices", s.addDevice)
	route("GET /api/devices/{id}", s.getDevice)
	route("PUT /api/devices/{id}", s.updateDevice)
	route("DELETE /api/devices/{id}", s.deleteDevice)
	route("POST /api/devices/{id}/poll", s.pollDevice)
	route("GET /api/devices/{id}/history", s.history)
	route("GET /api/printers", s.printers)
	route("GET /api/topology", s.topology)
	route("GET /api/alerts", s.alerts)
	route("POST /api/alerts/{id}/ack", s.ackAlert)
	route("GET /api/events", s.events)
	route("GET /api/config", s.getConfig)
	route("PUT /api/config", s.putConfig)
	route("GET /api/credentials", s.listCreds)
	route("POST /api/credentials", s.saveCred)
	route("PUT /api/credentials/{id}", s.saveCred)
	route("DELETE /api/credentials/{id}", s.deleteCred)
	route("GET /api/discovery", s.discoveryStatus)
	route("POST /api/discovery/run", s.runDiscovery)
	route("POST /api/poll", s.pollAll)
	route("POST /api/diagnose", s.diagnose)
	route("GET /api/quickstart", s.quickstartInfo)
	route("POST /api/quickstart", s.quickstart)
	route("POST /api/notify/test", s.testNotify)
	route("GET /api/export/devices.csv", s.exportDevices)
	route("GET /api/export/meters.csv", s.exportMeters)
	route("GET /metrics", s.metrics)

	return securityHeaders(mux)
}

// knownHost blocks DNS rebinding: with no login, a hostile web page could
// otherwise point its own domain at this server and read it from a visitor's
// browser. Only IP addresses, localhost and this machine's name are accepted.
func knownHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
	if host == "localhost" || net.ParseIP(host) != nil {
		return true
	}
	name, _ := os.Hostname()
	name = strings.ToLower(name)
	return name != "" && (host == name || strings.HasPrefix(host, name+"."))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !knownHost(r.Host) {
			http.Error(w, "unknown host name: open NetWatch by IP address, localhost or this computer's name", http.StatusMisdirectedRequest)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// guard: writes must be JSON, which a cross-site form cannot send, so another
// web page open in the same browser cannot change settings (CSRF).
func (s *Server) guard(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && !strings.HasPrefix(r.Header.Get("Content-Type"), jsonType) {
			writeErr(w, http.StatusUnsupportedMediaType, "requests must be JSON")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		h(w, r)
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", jsonType)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", jsonType)
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func fail(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	code := http.StatusInternalServerError
	var bad *badRequest
	if errors.As(err, &bad) {
		code = http.StatusBadRequest
	}
	writeErr(w, code, err.Error())
	return true
}

type badRequest struct{ msg string }

func (b *badRequest) Error() string { return b.msg }

func bad(msg string) error { return &badRequest{msg} }
