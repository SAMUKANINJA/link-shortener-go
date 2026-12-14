// Package httpapi exposes the shortener over HTTP: the JSON API, the redirects and the web UI.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SAMUKANINJA/link-shortener-go/internal/links"
	"github.com/SAMUKANINJA/link-shortener-go/internal/ratelimit"
	"github.com/SAMUKANINJA/link-shortener-go/internal/store"
)

// Config holds everything the server needs. Zero values are safe defaults.
type Config struct {
	Store  *store.Store
	Policy links.Policy
	// APIKey, when set, is required as "Authorization: Bearer <key>" on every /api route.
	APIKey string
	// BaseURL is the public address used in shortUrl (for example https://sho.rt).
	// When empty it is built from the request.
	BaseURL string
	// TrustProxy reads the client address from X-Forwarded-For / X-Forwarded-Proto.
	// Enable it only behind a reverse proxy you control.
	TrustProxy bool
	// Web is the static UI (index.html and assets). Nil disables the UI.
	Web    fs.FS
	Logger *slog.Logger
	Now    func() time.Time

	// Requests per minute and burst per client address.
	CreatePerMinute, CreateBurst     int
	ReadPerMinute, ReadBurst         int
	RedirectPerMinute, RedirectBurst int
}

// Server is an http.Handler.
type Server struct {
	cfg      Config
	mux      *http.ServeMux
	create   *ratelimit.Limiter
	read     *ratelimit.Limiter
	redirect *ratelimit.Limiter
}

const maxBody = 8 << 10 // 8 KiB is plenty for one link

func orDefault(v, d int) int {
	if v <= 0 {
		return d
	}
	return v
}

// New builds the server and its routes.
func New(cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	s := &Server{
		cfg:      cfg,
		mux:      http.NewServeMux(),
		create:   ratelimit.NewWithClock(orDefault(cfg.CreatePerMinute, 30), orDefault(cfg.CreateBurst, 10), cfg.Now),
		read:     ratelimit.NewWithClock(orDefault(cfg.ReadPerMinute, 240), orDefault(cfg.ReadBurst, 60), cfg.Now),
		redirect: ratelimit.NewWithClock(orDefault(cfg.RedirectPerMinute, 600), orDefault(cfg.RedirectBurst, 120), cfg.Now),
	}

	api := func(l *ratelimit.Limiter, h http.HandlerFunc) http.Handler {
		return s.limit(l, s.requireKey(h))
	}
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.Handle("POST /api/links", api(s.create, s.createLink))
	s.mux.Handle("GET /api/links", api(s.read, s.listLinks))
	s.mux.Handle("GET /api/links/{slug}", api(s.read, s.getLink))
	s.mux.Handle("GET /api/links/{slug}/stats", api(s.read, s.linkStats))
	s.mux.Handle("DELETE /api/links/{slug}", api(s.create, s.deleteLink))
	s.mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "route_not_found", "No such API route.")
	}))
	s.mux.Handle("GET /{slug}", s.limit(s.redirect, http.HandlerFunc(s.follow)))
	if cfg.Web != nil {
		files := http.FileServerFS(cfg.Web)
		s.mux.Handle("GET /{$}", files)
		s.mux.Handle("GET /assets/", files)
	}
	return s
}

// ServeHTTP adds security headers, recovers from panics and logs each request.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := s.cfg.Now()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")

	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	defer func() {
		if p := recover(); p != nil {
			s.cfg.Logger.Error("panic", "method", r.Method, "path", r.URL.Path, "panic", fmt.Sprint(p))
			if !rec.wrote {
				writeError(rec, http.StatusInternalServerError, "internal", "Something went wrong.")
			}
		}
		s.cfg.Logger.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
			"ms", s.cfg.Now().Sub(start).Milliseconds())
	}()
	s.mux.ServeHTTP(rec, r)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

// ---- middleware ----

func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			// The last entry is the one added by our own proxy; earlier ones can be forged.
			if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) limit(l *ratelimit.Limiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, wait := l.Allow(s.clientIP(r))
		if !ok {
			secs := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
			writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again shortly.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireKey(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if s.cfg.APIKey == "" {
			next(w, r)
			return
		}
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.APIKey)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="linkpulse"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "A valid API key is required.")
			return
		}
		next(w, r)
	})
}

// ---- helpers ----

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}

var validationMessages = map[error]string{
	links.ErrURLRequired:    "Give the address to shorten in \"url\".",
	links.ErrURLTooLong:     "The address is longer than 2048 characters.",
	links.ErrURLInvalid:     "The address is not a valid URL with a host.",
	links.ErrURLScheme:      "Only http and https addresses can be shortened.",
	links.ErrURLCredentials: "Addresses with a user name or password are refused.",
	links.ErrURLPrivateHost: "Addresses on private, local or numeric hosts are refused.",
	links.ErrURLSelf:        "A short link cannot point to this shortener.",
	links.ErrSlugInvalid:    "A custom slug has 3 to 32 letters, digits, - or _.",
	links.ErrSlugReserved:   "That slug is reserved.",
	links.ErrExpiryInvalid:  "expiresInHours must be between 0 (never) and 8760.",
}

func (s *Server) writeValidation(w http.ResponseWriter, err error) {
	if msg, ok := validationMessages[err]; ok {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), msg)
		return
	}
	s.internal(w, err)
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	s.cfg.Logger.Error("internal error", "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
}

func (s *Server) baseURL(r *http.Request) string {
	if s.cfg.BaseURL != "" {
		return s.cfg.BaseURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if s.cfg.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

type linkView struct {
	links.Link
	ShortURL string `json:"shortUrl"`
	Expired  bool   `json:"expired"`
}

func (s *Server) view(r *http.Request, l links.Link) linkView {
	return linkView{Link: l, ShortURL: s.baseURL(r) + "/" + l.Slug, Expired: l.Expired(s.cfg.Now())}
}

func queryInt(r *http.Request, name string, def, lo, hi int) (int, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, false
	}
	return n, true
}

// ---- handlers ----

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.cfg.Store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type createRequest struct {
	URL            string `json:"url"`
	Slug           string `json:"slug"`
	ExpiresInHours int    `json:"expiresInHours"`
}

func (s *Server) createLink(w http.ResponseWriter, r *http.Request) {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the body as application/json.")
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	var req createRequest
	if err := dec.Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "The request body is too large.")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "The body must be one JSON object with url, slug and expiresInHours.")
		return
	}
	if dec.More() {
		writeError(w, http.StatusBadRequest, "invalid_json", "The body must hold a single JSON object.")
		return
	}

	policy := s.cfg.Policy
	policy.SelfHosts = append(append([]string{}, policy.SelfHosts...), hostOnly(r.Host))
	target, err := policy.NormalizeURL(req.URL)
	if err != nil {
		s.writeValidation(w, err)
		return
	}
	now := s.cfg.Now().UTC()
	expires, err := links.ExpiryFrom(now, req.ExpiresInHours)
	if err != nil {
		s.writeValidation(w, err)
		return
	}

	custom := strings.TrimSpace(req.Slug) != ""
	if custom {
		if err := links.CheckSlug(strings.TrimSpace(req.Slug)); err != nil {
			s.writeValidation(w, err)
			return
		}
	}
	for attempt := 0; ; attempt++ {
		slug := strings.TrimSpace(req.Slug)
		if !custom {
			if slug, err = links.NewSlug(); err != nil {
				s.internal(w, err)
				return
			}
			if links.CheckSlug(slug) != nil {
				continue // a reserved word such as "healthz"; draw again
			}
		}
		created, err := s.cfg.Store.Create(r.Context(), links.Link{Slug: slug, URL: target, CreatedAt: now, ExpiresAt: expires})
		switch {
		case err == nil:
			w.Header().Set("Location", "/api/links/"+created.Slug)
			writeJSON(w, http.StatusCreated, s.view(r, created))
			return
		case errors.Is(err, links.ErrSlugTaken) && custom:
			writeError(w, http.StatusConflict, "slug_taken", "That slug is already in use.")
			return
		case errors.Is(err, links.ErrSlugTaken) && attempt < 5:
			continue // a random slug collided; try another
		default:
			s.internal(w, err)
			return
		}
	}
}

func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}

func (s *Server) listLinks(w http.ResponseWriter, r *http.Request) {
	limit, ok1 := queryInt(r, "limit", 50, 1, 100)
	offset, ok2 := queryInt(r, "offset", 0, 0, math.MaxInt32)
	if !ok1 || !ok2 {
		writeError(w, http.StatusBadRequest, "invalid_query", "limit is 1 to 100 and offset is 0 or more.")
		return
	}
	items, total, err := s.cfg.Store.List(r.Context(), limit, offset)
	if err != nil {
		s.internal(w, err)
		return
	}
	views := make([]linkView, len(items))
	for i, l := range items {
		views[i] = s.view(r, l)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": views, "total": total, "limit": limit, "offset": offset})
}

func (s *Server) getLink(w http.ResponseWriter, r *http.Request) {
	l, err := s.cfg.Store.Get(r.Context(), r.PathValue("slug"))
	if errors.Is(err, links.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "No link with that slug.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.view(r, l))
}

func (s *Server) linkStats(w http.ResponseWriter, r *http.Request) {
	days, ok := queryInt(r, "days", 30, 1, 90)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_query", "days is 1 to 90.")
		return
	}
	st, err := s.cfg.Store.Stats(r.Context(), r.PathValue("slug"), days, s.cfg.Now())
	if errors.Is(err, links.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "No link with that slug.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) deleteLink(w http.ResponseWriter, r *http.Request) {
	err := s.cfg.Store.Delete(r.Context(), r.PathValue("slug"))
	if errors.Is(err, links.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "No link with that slug.")
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	w.Header().Set("Cache-Control", "no-store") // every visit must reach us to be counted
	if links.CheckSlug(slug) != nil {
		notFoundPage(w)
		return
	}
	id, target, expires, err := s.cfg.Store.Target(r.Context(), slug)
	if errors.Is(err, links.ErrNotFound) {
		notFoundPage(w)
		return
	} else if err != nil {
		s.internal(w, err)
		return
	}
	now := s.cfg.Now()
	if expires != nil && !now.Before(*expires) {
		page(w, http.StatusGone, "This link has expired.")
		return
	}
	if r.Method == http.MethodGet {
		ua := r.UserAgent()
		click := store.Click{
			At:       now,
			Referrer: links.ReferrerHost(r.Referer()),
			Device:   links.DeviceOf(ua),
			Visitor:  s.cfg.Store.VisitorID(s.clientIP(r), ua, now),
		}
		// Count the click even if the visitor's connection drops right after the redirect.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
		if err := s.cfg.Store.RecordClick(ctx, id, click); err != nil {
			s.cfg.Logger.Warn("click not recorded", "err", err)
		}
		cancel()
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func notFoundPage(w http.ResponseWriter) {
	page(w, http.StatusNotFound, "This short link does not exist.")
}

func page(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, "<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\"><title>%d</title>"+
		"<link rel=\"stylesheet\" href=\"/assets/styles.css\"></head><body class=\"plain\"><main><h1>%d</h1><p>%s</p>"+
		"<p><a href=\"/\">LinkPulse</a></p></main></body></html>", status, status, msg)
}
