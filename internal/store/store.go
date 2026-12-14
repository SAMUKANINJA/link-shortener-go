// Package store keeps links and clicks in an embedded SQLite database (pure Go, no CGO).
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SAMUKANINJA/link-shortener-go/internal/links"
	_ "modernc.org/sqlite"
)

// Store is safe for concurrent use.
type Store struct {
	db   *sql.DB
	salt []byte
}

const schema = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS links (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	slug       TEXT NOT NULL UNIQUE COLLATE NOCASE,
	url        TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER
);
CREATE TABLE IF NOT EXISTS clicks (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	link_id  INTEGER NOT NULL REFERENCES links(id) ON DELETE CASCADE,
	at       INTEGER NOT NULL,
	referrer TEXT NOT NULL DEFAULT '',
	device   TEXT NOT NULL,
	visitor  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS clicks_link_at ON clicks(link_id, at);
`

// Open opens (or creates) the database file. Use ":memory:" for a throwaway database.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	dsn += sep + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer at a time; a single connection keeps writes ordered and
	// avoids "database is locked" under load. Reads are fast enough for this service.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	s := &Store{db: db}
	if s.salt, err = s.loadSalt(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

// Ping checks the database for the health endpoint.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// loadSalt returns a random secret created on first start. It is mixed into visitor
// hashes so raw IP addresses are never stored and hashes can't be reversed with a lookup table.
func (s *Store) loadSalt(ctx context.Context) ([]byte, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = 'visitor_salt'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		v = hex.EncodeToString(b)
		if _, err := s.db.ExecContext(ctx, `INSERT INTO meta(key, value) VALUES('visitor_salt', ?)`, v); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return hex.DecodeString(v)
}

// VisitorID is a one-way hash of the visitor for the given day, used only to count unique
// visitors. It changes every day, so a visitor can't be followed across days.
func (s *Store) VisitorID(ip, userAgent string, day time.Time) string {
	h := sha256.New()
	h.Write(s.salt)
	h.Write([]byte(day.UTC().Format("2006-01-02")))
	h.Write([]byte{0})
	h.Write([]byte(ip))
	h.Write([]byte{0})
	h.Write([]byte(userAgent))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func toMillis(t time.Time) int64 { return t.UTC().UnixMilli() }
func fromMillis(ms int64) time.Time {
	return time.UnixMilli(ms).UTC()
}

// Create inserts a link. It returns links.ErrSlugTaken when the slug exists (case-insensitive).
func (s *Store) Create(ctx context.Context, l links.Link) (links.Link, error) {
	var exp any
	if l.ExpiresAt != nil {
		exp = toMillis(*l.ExpiresAt)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO links(slug, url, created_at, expires_at) VALUES(?, ?, ?, ?)`,
		l.Slug, l.URL, toMillis(l.CreatedAt), exp)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return links.Link{}, links.ErrSlugTaken
		}
		return links.Link{}, err
	}
	return s.Get(ctx, l.Slug)
}

const linkColumns = `l.slug, l.url, l.created_at, l.expires_at,
	(SELECT COUNT(*) FROM clicks c WHERE c.link_id = l.id AND c.device != 'bot')`

func scanLink(row interface{ Scan(...any) error }) (links.Link, error) {
	var l links.Link
	var created int64
	var expires sql.NullInt64
	if err := row.Scan(&l.Slug, &l.URL, &created, &expires, &l.Clicks); err != nil {
		return links.Link{}, err
	}
	l.CreatedAt = fromMillis(created)
	if expires.Valid {
		t := fromMillis(expires.Int64)
		l.ExpiresAt = &t
	}
	return l, nil
}

// Get returns one link with its human click count.
func (s *Store) Get(ctx context.Context, slug string) (links.Link, error) {
	l, err := scanLink(s.db.QueryRowContext(ctx, `SELECT `+linkColumns+` FROM links l WHERE l.slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return links.Link{}, links.ErrNotFound
	}
	return l, err
}

// List returns links, newest first, and the total count.
func (s *Store) List(ctx context.Context, limit, offset int) ([]links.Link, int, error) {
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM links`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+linkColumns+` FROM links l ORDER BY l.created_at DESC, l.id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []links.Link{}
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// Delete removes a link and its clicks.
func (s *Store) Delete(ctx context.Context, slug string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM links WHERE slug = ?`, slug)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return links.ErrNotFound
	}
	return nil
}

// Target returns what the redirect needs: the link's id, URL and expiry.
func (s *Store) Target(ctx context.Context, slug string) (id int64, target string, expiresAt *time.Time, err error) {
	var exp sql.NullInt64
	err = s.db.QueryRowContext(ctx, `SELECT id, url, expires_at FROM links WHERE slug = ?`, slug).Scan(&id, &target, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil, links.ErrNotFound
	}
	if exp.Valid {
		t := fromMillis(exp.Int64)
		expiresAt = &t
	}
	return id, target, expiresAt, err
}

// Click is one recorded visit.
type Click struct {
	At       time.Time
	Referrer string
	Device   links.Device
	Visitor  string
}

// RecordClick stores a visit to a link.
func (s *Store) RecordClick(ctx context.Context, linkID int64, c Click) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO clicks(link_id, at, referrer, device, visitor) VALUES(?, ?, ?, ?, ?)`,
		linkID, toMillis(c.At), c.Referrer, string(c.Device), c.Visitor)
	return err
}

// Stats summarises the human clicks of a link over the last days, ending today (UTC).
type Stats struct {
	Days           int        `json:"days"`
	Clicks         int64      `json:"clicks"`
	UniqueVisitors int64      `json:"uniqueVisitors"`
	BotHits        int64      `json:"botHits"`
	Daily          []DayCount `json:"daily"`
	Referrers      []Count    `json:"referrers"`
	Devices        []Count    `json:"devices"`
}

type DayCount struct {
	Date   string `json:"date"`
	Clicks int64  `json:"clicks"`
}

type Count struct {
	Name   string `json:"name"`
	Clicks int64  `json:"clicks"`
}

// Stats returns daily clicks (with zero days filled in), top referrers and devices.
func (s *Store) Stats(ctx context.Context, slug string, days int, now time.Time) (Stats, error) {
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM links WHERE slug = ?`, slug).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Stats{}, links.ErrNotFound
		}
		return Stats{}, err
	}
	today := now.UTC().Truncate(24 * time.Hour)
	from := today.AddDate(0, 0, -(days - 1))
	st := Stats{Days: days, Daily: make([]DayCount, days), Referrers: []Count{}, Devices: []Count{}}
	index := map[string]int{}
	for i := range days {
		d := from.AddDate(0, 0, i).Format("2006-01-02")
		st.Daily[i] = DayCount{Date: d}
		index[d] = i
	}
	since := toMillis(from)

	err := s.db.QueryRowContext(ctx, `SELECT
			COUNT(*) FILTER (WHERE device != 'bot'),
			COUNT(DISTINCT CASE WHEN device != 'bot' THEN visitor END),
			COUNT(*) FILTER (WHERE device = 'bot')
		FROM clicks WHERE link_id = ? AND at >= ?`, id, since).Scan(&st.Clicks, &st.UniqueVisitors, &st.BotHits)
	if err != nil {
		return Stats{}, err
	}

	rows, err := s.db.QueryContext(ctx, `SELECT strftime('%Y-%m-%d', at / 1000, 'unixepoch') AS day, COUNT(*)
		FROM clicks WHERE link_id = ? AND at >= ? AND device != 'bot' GROUP BY day`, id, since)
	if err != nil {
		return Stats{}, err
	}
	for rows.Next() {
		var day string
		var n int64
		if err := rows.Scan(&day, &n); err != nil {
			rows.Close()
			return Stats{}, err
		}
		if i, ok := index[day]; ok {
			st.Daily[i].Clicks = n
		}
	}
	rows.Close()

	if st.Referrers, err = s.counts(ctx, `SELECT CASE WHEN referrer = '' THEN '(direct)' ELSE referrer END AS name, COUNT(*) AS n
		FROM clicks WHERE link_id = ? AND at >= ? AND device != 'bot' GROUP BY name ORDER BY n DESC, name LIMIT 10`, id, since); err != nil {
		return Stats{}, err
	}
	if st.Devices, err = s.counts(ctx, `SELECT device, COUNT(*) AS n
		FROM clicks WHERE link_id = ? AND at >= ? AND device != 'bot' GROUP BY device ORDER BY n DESC, device`, id, since); err != nil {
		return Stats{}, err
	}
	return st, nil
}

func (s *Store) counts(ctx context.Context, query string, args ...any) ([]Count, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Count{}
	for rows.Next() {
		var c Count
		if err := rows.Scan(&c.Name, &c.Clicks); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
