package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/SAMUKANINJA/link-shortener-go/internal/links"
	"github.com/SAMUKANINJA/link-shortener-go/internal/store"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type env struct {
	t     *testing.T
	srv   *Server
	clock *fakeClock
}

func newEnv(t *testing.T, mutate func(*Config)) *env {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	clock := &fakeClock{t: time.Date(2026, 5, 4, 12, 0, 0, 0, time.UTC)}
	cfg := Config{
		Store: st,
		Now:   clock.Now,
		Web: fstest.MapFS{
			"index.html":    {Data: []byte("<!doctype html><title>LinkPulse</title>")},
			"assets/app.js": {Data: []byte("console.log(1)")},
		},
	}
	if mutate != nil {
		mutate(&cfg)
	}
	return &env{t: t, srv: New(cfg), clock: clock}
}

func (e *env) do(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	var r *http.Request
	if body != "" {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	r.Host = "sho.rt"
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, r)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("bad JSON %q: %v", w.Body.String(), err)
	}
	return v
}

func errCode(t *testing.T, w *httptest.ResponseRecorder) string {
	return decode[map[string]apiError](t, w)["error"].Code
}

const browser = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120"

func TestCreateRedirectAndStats(t *testing.T) {
	e := newEnv(t, nil)
	w := e.do("POST", "/api/links", `{"url":"https://example.com/docs?a=1","slug":"docs"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	got := decode[linkView](t, w)
	if got.ShortURL != "http://sho.rt/docs" || got.URL != "https://example.com/docs?a=1" {
		t.Fatalf("created = %+v", got)
	}
	if w.Header().Get("Location") != "/api/links/docs" {
		t.Fatalf("Location = %q", w.Header().Get("Location"))
	}

	w = e.do("GET", "/docs", "", "User-Agent", browser, "Referer", "https://www.google.com/search?q=private")
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://example.com/docs?a=1" {
		t.Fatalf("redirect = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("redirects must not be cached, or later clicks are lost")
	}
	e.do("GET", "/docs", "", "User-Agent", "curl/8.5.0") // bot
	e.do("HEAD", "/docs", "", "User-Agent", browser)     // HEAD is not a click

	st := decode[store.Stats](t, e.do("GET", "/api/links/docs/stats?days=7", ""))
	if st.Clicks != 1 || st.BotHits != 1 || st.UniqueVisitors != 1 {
		t.Fatalf("stats = %+v", st)
	}
	if len(st.Referrers) != 1 || st.Referrers[0].Name != "google.com" {
		t.Fatalf("referrer must keep only the host: %+v", st.Referrers)
	}
}

func TestGeneratedSlug(t *testing.T) {
	e := newEnv(t, nil)
	w := e.do("POST", "/api/links", `{"url":"https://example.com"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	got := decode[linkView](t, w)
	if len(got.Slug) != links.GeneratedLen {
		t.Fatalf("generated slug %q", got.Slug)
	}
	if e.do("GET", "/"+got.Slug, "").Code != http.StatusFound {
		t.Fatal("generated slug does not redirect")
	}
}

func TestValidationErrors(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.CreateBurst = 100 })
	e.do("POST", "/api/links", `{"url":"https://example.com","slug":"taken"}`)
	cases := []struct {
		body   string
		status int
		code   string
	}{
		{`{"url":"http://127.0.0.1:8080/admin"}`, 422, "url_private_host"},
		{`{"url":"javascript:alert(1)"}`, 422, "url_invalid"},
		{`{"url":"https://sho.rt/loop"}`, 422, "url_points_to_shortener"},
		{`{"url":"https://example.com","slug":"a b"}`, 422, "slug_invalid"},
		{`{"url":"https://example.com","slug":"api"}`, 422, "slug_reserved"},
		{`{"url":"https://example.com","slug":"TAKEN"}`, 409, "slug_taken"},
		{`{"url":"https://example.com","expiresInHours":99999}`, 422, "expiry_invalid"},
		{`{"url":"https://example.com","admin":true}`, 400, "invalid_json"},
		{`{"url":"https://example.com"}{"url":"x"}`, 400, "invalid_json"},
		{`not json`, 400, "invalid_json"},
		{`{"url":"https://example.com/` + strings.Repeat("a", 9000) + `"}`, 413, "body_too_large"},
	}
	for _, c := range cases {
		w := e.do("POST", "/api/links", c.body)
		if w.Code != c.status || errCode(t, w) != c.code {
			t.Errorf("%.60s → %d %s, want %d %s", c.body, w.Code, errCode(t, w), c.status, c.code)
		}
	}
	r := httptest.NewRequest("POST", "/api/links", strings.NewReader(`{"url":"https://example.com"}`))
	r.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain body = %d, want 415", w.Code)
	}
}

func TestExpiredLinkIsGone(t *testing.T) {
	e := newEnv(t, nil)
	e.do("POST", "/api/links", `{"url":"https://example.com","slug":"flash","expiresInHours":1}`)
	if w := e.do("GET", "/flash", "", "User-Agent", browser); w.Code != http.StatusFound {
		t.Fatalf("before expiry = %d", w.Code)
	}
	e.clock.Add(time.Hour)
	if w := e.do("GET", "/flash", "", "User-Agent", browser); w.Code != http.StatusGone {
		t.Fatalf("after expiry = %d, want 410", w.Code)
	}
	if v := decode[linkView](t, e.do("GET", "/api/links/flash", "")); !v.Expired {
		t.Fatal("API must report the link as expired")
	}
}

func TestListGetDelete(t *testing.T) {
	e := newEnv(t, nil)
	for _, s := range []string{"one", "two", "three"} {
		e.do("POST", "/api/links", `{"url":"https://example.com/`+s+`","slug":"`+s+`"}`)
		e.clock.Add(time.Second)
	}
	page := decode[struct {
		Items []linkView `json:"items"`
		Total int        `json:"total"`
	}](t, e.do("GET", "/api/links?limit=2", ""))
	if page.Total != 3 || len(page.Items) != 2 || page.Items[0].Slug != "three" {
		t.Fatalf("list = %+v", page)
	}
	if w := e.do("GET", "/api/links?limit=500", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("limit 500 = %d", w.Code)
	}
	if w := e.do("DELETE", "/api/links/two", ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", w.Code)
	}
	if w := e.do("GET", "/api/links/two", ""); w.Code != http.StatusNotFound {
		t.Fatalf("get deleted = %d", w.Code)
	}
	if w := e.do("GET", "/two", ""); w.Code != http.StatusNotFound {
		t.Fatalf("redirect deleted = %d", w.Code)
	}
	if w := e.do("GET", "/api/nothing", ""); w.Code != http.StatusNotFound || errCode(t, w) != "route_not_found" {
		t.Fatalf("unknown API route = %d", w.Code)
	}
}

func TestAPIKey(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.APIKey = "correct-horse-battery-staple" })
	if w := e.do("GET", "/api/links", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("no key = %d", w.Code)
	}
	if w := e.do("GET", "/api/links", "", "Authorization", "Bearer wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key = %d", w.Code)
	}
	if w := e.do("POST", "/api/links", `{"url":"https://example.com","slug":"ok1"}`, "Authorization", "Bearer correct-horse-battery-staple"); w.Code != http.StatusCreated {
		t.Fatalf("right key = %d", w.Code)
	}
	if w := e.do("GET", "/ok1", ""); w.Code != http.StatusFound {
		t.Fatalf("redirects stay public, got %d", w.Code)
	}
	if w := e.do("GET", "/healthz", ""); w.Code != http.StatusOK {
		t.Fatalf("healthz = %d", w.Code)
	}
}

func TestRateLimit(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.CreatePerMinute, c.CreateBurst = 60, 2 })
	for i := range 2 {
		if w := e.do("POST", "/api/links", `{"url":"https://example.com"}`); w.Code != http.StatusCreated {
			t.Fatalf("request %d = %d", i+1, w.Code)
		}
	}
	w := e.do("POST", "/api/links", `{"url":"https://example.com"}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" || errCode(t, w) != "rate_limited" {
		t.Fatalf("3rd = %d Retry-After=%q", w.Code, w.Header().Get("Retry-After"))
	}
	e.clock.Add(time.Second)
	if w := e.do("POST", "/api/links", `{"url":"https://example.com"}`); w.Code != http.StatusCreated {
		t.Fatalf("after refill = %d", w.Code)
	}
}

func TestTrustProxyUsesLastForwardedAddress(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.TrustProxy = true })
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.2:5555"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.9")
	if got := e.srv.clientIP(r); got != "203.0.113.9" {
		t.Fatalf("clientIP = %q", got)
	}
	plain := newEnv(t, nil)
	if got := plain.srv.clientIP(r); got != "10.0.0.2" {
		t.Fatalf("without TrustProxy clientIP = %q", got)
	}
}

func TestSecurityHeadersAndUI(t *testing.T) {
	e := newEnv(t, nil)
	w := e.do("GET", "/", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "LinkPulse") {
		t.Fatalf("UI = %d %q", w.Code, w.Body)
	}
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options"} {
		if w.Header().Get(h) == "" {
			t.Errorf("missing %s", h)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Error("CSP must forbid inline and third-party scripts")
	}
	if w := e.do("GET", "/assets/app.js", ""); w.Code != http.StatusOK {
		t.Fatalf("asset = %d", w.Code)
	}
	if w := e.do("GET", "/missing", ""); w.Code != http.StatusNotFound {
		t.Fatalf("unknown slug = %d", w.Code)
	}
}
