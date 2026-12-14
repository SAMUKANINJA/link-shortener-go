package links

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNormalizeURL(t *testing.T) {
	p := Policy{SelfHosts: []string{"sho.rt"}}
	cases := []struct {
		in   string
		want string
		err  error
	}{
		{"  https://Example.com/a?b=1  ", "https://example.com/a?b=1", nil},
		{"HTTP://example.com", "http://example.com", nil},
		{"", "", ErrURLRequired},
		{"https://" + strings.Repeat("a", 2050), "", ErrURLTooLong},
		{"example.com/no-scheme", "", ErrURLInvalid},
		{"javascript:alert(1)", "", ErrURLInvalid},
		{"ftp://example.com/file", "", ErrURLScheme},
		{"https://user:pass@example.com", "", ErrURLCredentials},
		{"http://localhost:3000", "", ErrURLPrivateHost},
		{"http://127.0.0.1/admin", "", ErrURLPrivateHost},
		{"http://10.1.2.3", "", ErrURLPrivateHost},
		{"http://192.168.0.10", "", ErrURLPrivateHost},
		{"http://169.254.169.254/latest/meta-data", "", ErrURLPrivateHost},
		{"http://100.64.1.1", "", ErrURLPrivateHost},
		{"http://[::1]:8080", "", ErrURLPrivateHost},
		{"http://[::ffff:127.0.0.1]", "", ErrURLPrivateHost},
		{"http://2130706433", "", ErrURLPrivateHost},
		{"http://0x7f000001", "", ErrURLPrivateHost},
		{"http://printer.local", "", ErrURLPrivateHost},
		{"https://SHO.RT/abc", "", ErrURLSelf},
		{"https://8.8.8.8/dns", "https://8.8.8.8/dns", nil},
		{"https://1e100.net", "https://1e100.net", nil},
	}
	for _, c := range cases {
		got, err := p.NormalizeURL(c.in)
		if !errors.Is(err, c.err) || got != c.want {
			t.Errorf("NormalizeURL(%.40q) = %q, %v; want %q, %v", c.in, got, err, c.want, c.err)
		}
	}
	if _, err := (Policy{AllowPrivate: true}).NormalizeURL("http://localhost:3000"); err != nil {
		t.Errorf("AllowPrivate should accept localhost, got %v", err)
	}
}

func TestCheckSlug(t *testing.T) {
	for _, ok := range []string{"abc", "spring-sale_2026", strings.Repeat("x", 32)} {
		if err := CheckSlug(ok); err != nil {
			t.Errorf("CheckSlug(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"ab", strings.Repeat("x", 33), "has space", "../etc", "ação"} {
		if err := CheckSlug(bad); !errors.Is(err, ErrSlugInvalid) {
			t.Errorf("CheckSlug(%q) = %v, want ErrSlugInvalid", bad, err)
		}
	}
	for _, r := range []string{"api", "API", "healthz", "assets"} {
		if err := CheckSlug(r); !errors.Is(err, ErrSlugReserved) {
			t.Errorf("CheckSlug(%q) = %v, want ErrSlugReserved", r, err)
		}
	}
}

func TestNewSlug(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		s, err := NewSlug()
		if err != nil {
			t.Fatal(err)
		}
		if len(s) != GeneratedLen || strings.ContainsAny(s, "lI1O0") {
			t.Fatalf("bad slug %q", s)
		}
		if seen[s] {
			t.Fatalf("duplicate slug %q in 2000 draws", s)
		}
		seen[s] = true
	}
}

func TestExpiryFrom(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if e, err := ExpiryFrom(now, 0); e != nil || err != nil {
		t.Fatalf("0 hours = %v, %v; want never", e, err)
	}
	e, err := ExpiryFrom(now, 24)
	if err != nil || !e.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("24 hours = %v, %v", e, err)
	}
	for _, h := range []int{-1, MaxExpiryHours + 1} {
		if _, err := ExpiryFrom(now, h); !errors.Is(err, ErrExpiryInvalid) {
			t.Errorf("ExpiryFrom(%d) = %v", h, err)
		}
	}
	l := Link{ExpiresAt: e}
	if l.Expired(now) || !l.Expired(now.Add(24*time.Hour)) {
		t.Error("Expired boundary is wrong")
	}
}

func TestDeviceOf(t *testing.T) {
	cases := map[string]Device{
		"":           Bot,
		"curl/8.5.0": Bot,
		"Mozilla/5.0 (compatible; Googlebot/2.1)":                Bot,
		"Slackbot-LinkExpanding 1.0":                             Bot,
		"Mozilla/5.0 (X11; Linux x86_64) HeadlessChrome/120":     Bot,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X)": Mobile,
		"Mozilla/5.0 (Linux; Android 14; Pixel 8) Mobile Safari": Mobile,
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120":   Desktop,
	}
	for ua, want := range cases {
		if got := DeviceOf(ua); got != want {
			t.Errorf("DeviceOf(%q) = %s, want %s", ua, got, want)
		}
	}
}

func TestReferrerHost(t *testing.T) {
	cases := map[string]string{
		"":                                       "",
		"https://www.Google.com/search?q=secret": "google.com",
		"https://news.ycombinator.com/item?id=1": "news.ycombinator.com",
		"android-app://com.slack/":               "",
		"not a url":                              "",
	}
	for in, want := range cases {
		if got := ReferrerHost(in); got != want {
			t.Errorf("ReferrerHost(%q) = %q, want %q", in, got, want)
		}
	}
}
