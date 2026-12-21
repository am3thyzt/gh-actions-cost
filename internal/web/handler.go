package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/am3thyzt/gh-actions-cost/internal/i18n"
)

//go:embed assets
var assets embed.FS

// requestedWith is the header the page sends with a refresh. Browsers must
// ask before sending a custom header to another origin, and this server
// never answers such a preflight, so other sites cannot trigger a read.
const (
	requestedWith      = "X-Requested-With"
	requestedWithValue = "gh-actions-cost"
)

// contentSecurityPolicy allows only same-origin scripts, styles and API
// requests, so the page cannot load anything from the network.
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type handler struct {
	cfg      Config
	mux      *http.ServeMux
	hosts    map[string]bool // accepted Host values
	origins  map[string]bool // accepted Origin values
	catalogs map[string][]byte
}

func newHandler(cfg Config, port int) (*handler, error) {
	static, err := fs.Sub(assets, "assets")
	if err != nil {
		return nil, err
	}
	catalogs, err := i18n.Files()
	if err != nil {
		return nil, err
	}
	h := &handler{
		cfg:      cfg,
		mux:      http.NewServeMux(),
		hosts:    map[string]bool{},
		origins:  map[string]bool{},
		catalogs: catalogs,
	}
	for _, name := range []string{loopback, "localhost"} {
		addr := name + ":" + strconv.Itoa(port)
		h.hosts[addr] = true
		h.origins["http://"+addr] = true
		if port == 80 {
			// Browsers omit the default HTTP port from Host and Origin.
			h.hosts[name] = true
			h.origins["http://"+name] = true
		}
	}
	index, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return nil, err
	}
	h.mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
	files := http.StripPrefix("/assets/", http.FileServerFS(static))
	h.mux.HandleFunc("GET /assets/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r) // no directory listings
			return
		}
		files.ServeHTTP(w, r)
	})
	h.mux.HandleFunc("GET /api/bootstrap", h.bootstrap)
	h.mux.HandleFunc("GET /api/i18n/{lang}", h.catalog)
	h.mux.HandleFunc("GET /api/report", h.report)
	h.mux.HandleFunc("POST /api/refresh", h.refresh)
	return h, nil
}

// ServeHTTP rejects requests addressed to another host or sent from another
// site before routing them. Checking Host defeats DNS rebinding: a page on
// another domain that resolves to 127.0.0.1 still sends its own name.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hdr := w.Header()
	hdr.Set("Content-Security-Policy", contentSecurityPolicy)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("X-Frame-Options", "DENY")
	hdr.Set("Referrer-Policy", "no-referrer")
	hdr.Set("Cross-Origin-Opener-Policy", "same-origin")
	hdr.Set("Cross-Origin-Resource-Policy", "same-origin")
	hdr.Set("Cache-Control", "no-store")

	if !h.hosts[strings.ToLower(r.Host)] {
		writeError(w, http.StatusMisdirectedRequest, "invalid_host", "this server only answers requests for its own 127.0.0.1 address")
		return
	}
	if !h.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "cross_origin", "requests from other sites are not allowed")
		return
	}
	h.mux.ServeHTTP(w, r)
}

// sameOrigin reports whether r comes from the dashboard itself or from the
// user, such as an address typed into the browser. A request that changes
// state must carry the dashboard's Origin and its custom header.
func (h *handler) sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	origin := r.Header.Get("Origin")
	if origin != "" && !h.origins[strings.ToLower(origin)] {
		return false
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	return origin != "" && r.Header.Get(requestedWith) == requestedWithValue
}

func (h *handler) catalog(w http.ResponseWriter, r *http.Request) {
	b, ok := h.catalogs[r.PathValue("lang")]
	if !ok {
		writeError(w, http.StatusNotFound, "unknown_language", "unknown language")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(b)
}
