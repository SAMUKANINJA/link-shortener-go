// Package links holds the rules of the shortener: what a valid link and slug look like,
// how slugs are generated, and how a click is classified. It has no I/O.
package links

import (
	"crypto/rand"
	"errors"
	"math/big"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Link is a short link as stored and returned by the API.
type Link struct {
	Slug      string     `json:"slug"`
	URL       string     `json:"url"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	Clicks    int64      `json:"clicks"`
}

// Expired reports whether the link no longer redirects at the given time.
func (l Link) Expired(now time.Time) bool {
	return l.ExpiresAt != nil && !now.Before(*l.ExpiresAt)
}

// Errors returned by validation. The HTTP layer maps them to stable error codes.
var (
	ErrURLRequired    = errors.New("url_required")
	ErrURLTooLong     = errors.New("url_too_long")
	ErrURLInvalid     = errors.New("url_invalid")
	ErrURLScheme      = errors.New("url_scheme_not_allowed")
	ErrURLCredentials = errors.New("url_has_credentials")
	ErrURLPrivateHost = errors.New("url_private_host")
	ErrURLSelf        = errors.New("url_points_to_shortener")
	ErrSlugInvalid    = errors.New("slug_invalid")
	ErrSlugReserved   = errors.New("slug_reserved")
	ErrExpiryInvalid  = errors.New("expiry_invalid")
	ErrSlugTaken      = errors.New("slug_taken")
	ErrNotFound       = errors.New("not_found")
)

const (
	MaxURLLength   = 2048
	GeneratedLen   = 7
	alphabet       = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no look-alikes (l, 1, I, O, 0)
	MaxExpiryHours = 24 * 365
)

var slugPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{3,32}$`)

// Reserved slugs would shadow the API, the front end or common files.
var reserved = map[string]bool{
	"api": true, "app": true, "assets": true, "static": true, "healthz": true,
	"favicon.ico": true, "robots.txt": true, "index": true, "admin": true, "login": true,
}

// Policy configures URL checks.
type Policy struct {
	// AllowPrivate lets links point to loopback, private and link-local addresses.
	// Off by default so the service cannot be used to reach internal hosts.
	AllowPrivate bool
	// SelfHosts are host names of this service; links to them are refused to avoid redirect loops.
	SelfHosts []string
}

// NormalizeURL trims and checks a target URL and returns its canonical form.
func (p Policy) NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrURLRequired
	}
	if len(raw) > MaxURLLength {
		return "", ErrURLTooLong
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", ErrURLInvalid
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrURLScheme
	}
	if u.User != nil {
		return "", ErrURLCredentials
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.ContainsAny(host, " \t") {
		return "", ErrURLInvalid
	}
	for _, self := range p.SelfHosts {
		if self != "" && strings.EqualFold(host, self) {
			return "", ErrURLSelf
		}
	}
	if !p.AllowPrivate && isPrivateHost(host) {
		return "", ErrURLPrivateHost
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	return u.String(), nil
}

// isPrivateHost reports hosts that point inside a network: localhost names and
// loopback, private, link-local, unspecified or CGNAT IP literals.
func isPrivateHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		// Decimal or hex IPv4 forms such as http://2130706433/ are refused too.
		if ip4 := net.ParseIP(host); ip4 == nil && looksNumeric(host) {
			return true
		}
		return false
	}
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || cgnat.Contains(ip)
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func looksNumeric(host string) bool {
	h := strings.TrimPrefix(strings.ToLower(host), "0x")
	if h == "" {
		return false
	}
	for _, r := range h {
		if !strings.ContainsRune("0123456789abcdef.", r) {
			return false
		}
	}
	return strings.IndexFunc(host, func(r rune) bool { return r >= '0' && r <= '9' }) == 0
}

// CheckSlug validates a custom slug.
func CheckSlug(slug string) error {
	if !slugPattern.MatchString(slug) {
		return ErrSlugInvalid
	}
	if reserved[strings.ToLower(slug)] {
		return ErrSlugReserved
	}
	return nil
}

// NewSlug returns a random slug from an alphabet without look-alike characters.
func NewSlug() (string, error) {
	b := make([]byte, GeneratedLen)
	max := big.NewInt(int64(len(alphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[n.Int64()]
	}
	return string(b), nil
}

// ExpiryFrom turns "hours from now" into a time; 0 means the link never expires.
func ExpiryFrom(now time.Time, hours int) (*time.Time, error) {
	if hours == 0 {
		return nil, nil
	}
	if hours < 0 || hours > MaxExpiryHours {
		return nil, ErrExpiryInvalid
	}
	t := now.Add(time.Duration(hours) * time.Hour).UTC()
	return &t, nil
}

// Device is a coarse class of the client that clicked.
type Device string

const (
	Desktop Device = "desktop"
	Mobile  Device = "mobile"
	Bot     Device = "bot"
)

var botWords = []string{"bot", "crawler", "spider", "slurp", "facebookexternalhit", "preview", "curl/", "wget/", "python-requests", "go-http-client", "headless"}

// DeviceOf classifies a User-Agent. Bots (link previews, crawlers, scripts) are kept out of click stats.
func DeviceOf(userAgent string) Device {
	ua := strings.ToLower(userAgent)
	if ua == "" {
		return Bot
	}
	for _, w := range botWords {
		if strings.Contains(ua, w) {
			return Bot
		}
	}
	if strings.Contains(ua, "mobile") || strings.Contains(ua, "android") || strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad") {
		return Mobile
	}
	return Desktop
}

// ReferrerHost keeps only the host of a Referer header, so full URLs (which can hold
// private data in their query string) are never stored.
func ReferrerHost(referer string) string {
	if referer == "" {
		return ""
	}
	u, err := url.Parse(referer)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	if len(h) > 253 {
		return ""
	}
	return strings.TrimPrefix(h, "www.")
}
