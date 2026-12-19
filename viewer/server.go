package viewer

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sinmetalcraft/gcontactparse"
)

//go:embed static/index.html static/styles.css static/app.js
var staticFS embed.FS

// Options configures the web viewer HTTP handler.
type Options struct {
	// Notifications is the initial list of parsed notifications to serve.
	Notifications []*gcontactparse.ParsedNotification
	// SourceLabel describes where notifications came from (e.g., file path or Gmail label).
	SourceLabel string
	// RefreshFunc optionally reloads notifications when POST /api/refresh is called.
	RefreshFunc func(ctx context.Context) ([]*gcontactparse.ParsedNotification, error)
}

type apiResponse struct {
	Source        string                              `json:"source"`
	Count         int                                 `json:"count"`
	LoadedAt      time.Time                           `json:"loadedAt"`
	CanRefresh    bool                                `json:"canRefresh"`
	Notifications []*gcontactparse.ParsedNotification `json:"notifications"`
}

// Server serves the embedded web UI and JSON/NDJSON endpoints for parsed notifications.
type Server struct {
	mu            sync.RWMutex
	notifications []*gcontactparse.ParsedNotification
	loadedAt      time.Time
	sourceLabel   string
	refreshFunc   func(ctx context.Context) ([]*gcontactparse.ParsedNotification, error)
	indexTemplate string
	stylesCSS     []byte
	appJS         []byte
	mux           *http.ServeMux
}

// NewServer creates a viewer HTTP server handler.
func NewServer(opts Options) (*Server, error) {
	indexBytes, err := staticFS.ReadFile("static/index.html")
	if err != nil {
		return nil, fmt.Errorf("read embedded index.html: %w", err)
	}
	cssBytes, err := staticFS.ReadFile("static/styles.css")
	if err != nil {
		return nil, fmt.Errorf("read embedded styles.css: %w", err)
	}
	jsBytes, err := staticFS.ReadFile("static/app.js")
	if err != nil {
		return nil, fmt.Errorf("read embedded app.js: %w", err)
	}

	initial := opts.Notifications
	if initial == nil {
		initial = []*gcontactparse.ParsedNotification{}
	}

	s := &Server{
		notifications: initial,
		loadedAt:      time.Now().UTC(),
		sourceLabel:   opts.SourceLabel,
		refreshFunc:   opts.RefreshFunc,
		indexTemplate: string(indexBytes),
		stylesCSS:     cssBytes,
		appJS:         jsBytes,
		mux:           http.NewServeMux(),
	}

	s.mux.HandleFunc("GET /{$}", s.handleIndex)
	s.mux.HandleFunc("GET /static/styles.css", s.handleCSS)
	s.mux.HandleFunc("GET /static/app.js", s.handleJS)
	s.mux.HandleFunc("GET /api/notifications", s.handleNotifications)
	s.mux.HandleFunc("GET /api/export.ndjson", s.handleExportNDJSON)
	s.mux.HandleFunc("POST /api/refresh", s.handleRefresh)

	return s, nil
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	nonce, err := generateNonce()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	setCommonSecurityHeaders(w)
	csp := strings.Join([]string{
		"default-src 'self'",
		fmt.Sprintf("script-src 'nonce-%s' 'strict-dynamic'", nonce),
		"style-src 'self'",
		"img-src 'self' data:",
		"connect-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
		"require-trusted-types-for 'script'",
	}, "; ")
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	rendered := strings.ReplaceAll(s.indexTemplate, "__CSP_NONCE__", nonce)
	_, _ = io.WriteString(w, rendered)
}

func (s *Server) handleCSS(w http.ResponseWriter, r *http.Request) {
	setCommonSecurityHeaders(w)
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(s.stylesCSS)
}

func (s *Server) handleJS(w http.ResponseWriter, r *http.Request) {
	setCommonSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(s.appJS)
}

func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request) {
	setCommonSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	s.mu.RLock()
	resp := apiResponse{
		Source:        s.sourceLabel,
		Count:         len(s.notifications),
		LoadedAt:      s.loadedAt,
		CanRefresh:    s.refreshFunc != nil,
		Notifications: s.notifications,
	}
	s.mu.RUnlock()

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(resp)
}

func (s *Server) handleExportNDJSON(w http.ResponseWriter, r *http.Request) {
	setCommonSecurityHeaders(w)
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="notifications.ndjson"`)
	w.Header().Set("Cache-Control", "no-store")

	s.mu.RLock()
	items := append([]*gcontactparse.ParsedNotification(nil), s.notifications...)
	s.mu.RUnlock()

	_ = gcontactparse.WriteNDJSON(w, items)
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	setCommonSecurityHeaders(w)
	if !isSameOriginFetch(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if s.refreshFunc == nil {
		http.Error(w, "refresh not enabled", http.StatusNotImplemented)
		return
	}

	items, err := s.refreshFunc(r.Context())
	if err != nil {
		http.Error(w, fmt.Sprintf("refresh failed: %v", err), http.StatusInternalServerError)
		return
	}
	if items == nil {
		items = []*gcontactparse.ParsedNotification{}
	}

	s.mu.Lock()
	s.notifications = items
	s.loadedAt = time.Now().UTC()
	s.mu.Unlock()

	s.handleNotifications(w, r)
}

func setCommonSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
	w.Header().Set("Vary", "Sec-Fetch-Dest, Sec-Fetch-Mode, Sec-Fetch-Site")
}

func isSameOriginFetch(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site == "" {
		return true
	}
	return site == "same-origin" || site == "none"
}

func generateNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// LoadInputFile loads notifications from a JSON array or NDJSON file.
// It automatically detects whether the file contains already-parsed ParsedNotification
// records or RawEmail records (which it parses via gcontactparse.ParseAll).
func LoadInputFile(path string) ([]*gcontactparse.ParsedNotification, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return DecodeNotifications(raw)
}

// DecodeNotifications decodes a JSON array or NDJSON byte slice containing either
// ParsedNotification or RawEmail items.
func DecodeNotifications(raw []byte) ([]*gcontactparse.ParsedNotification, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []*gcontactparse.ParsedNotification{}, nil
	}

	var rawItems []json.RawMessage
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &rawItems); err != nil {
			return nil, err
		}
	} else {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		for {
			var elem json.RawMessage
			if err := dec.Decode(&elem); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return nil, err
			}
			rawItems = append(rawItems, elem)
		}
	}

	if len(rawItems) == 0 {
		return []*gcontactparse.ParsedNotification{}, nil
	}

	// Sniff the first item to determine whether it is ParsedNotification or RawEmail.
	var probe struct {
		Category string          `json:"category"`
		Content  json.RawMessage `json:"content"`
		TextBody string          `json:"textBody"`
		HTMLBody string          `json:"htmlBody"`
	}
	if err := json.Unmarshal(rawItems[0], &probe); err != nil {
		return nil, err
	}

	isParsed := probe.Category != "" || len(probe.Content) > 0
	if isParsed {
		out := make([]*gcontactparse.ParsedNotification, 0, len(rawItems))
		for _, item := range rawItems {
			var n gcontactparse.ParsedNotification
			if err := json.Unmarshal(item, &n); err != nil {
				return nil, err
			}
			if n.Projects == nil {
				n.Projects = []string{}
			}
			out = append(out, &n)
		}
		return out, nil
	}

	emails := make([]gcontactparse.RawEmail, 0, len(rawItems))
	for _, item := range rawItems {
		var e gcontactparse.RawEmail
		if err := json.Unmarshal(item, &e); err != nil {
			return nil, err
		}
		emails = append(emails, e)
	}
	return gcontactparse.ParseAll(emails)
}
