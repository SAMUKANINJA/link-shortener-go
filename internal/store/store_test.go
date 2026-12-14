package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/SAMUKANINJA/link-shortener-go/internal/links"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

var day0 = time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC)

func TestCreateGetListDelete(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	exp := day0.Add(48 * time.Hour)
	a, err := s.Create(ctx, links.Link{Slug: "first", URL: "https://a.example", CreatedAt: day0, ExpiresAt: &exp})
	if err != nil {
		t.Fatal(err)
	}
	if a.ExpiresAt == nil || !a.ExpiresAt.Equal(exp) || !a.CreatedAt.Equal(day0) {
		t.Fatalf("times not kept: %+v", a)
	}
	if _, err := s.Create(ctx, links.Link{Slug: "FIRST", URL: "https://b.example", CreatedAt: day0}); !errors.Is(err, links.ErrSlugTaken) {
		t.Fatalf("slugs must be unique regardless of case, got %v", err)
	}
	if _, err := s.Create(ctx, links.Link{Slug: "second", URL: "https://b.example", CreatedAt: day0.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	items, total, err := s.List(ctx, 10, 0)
	if err != nil || total != 2 || len(items) != 2 || items[0].Slug != "second" {
		t.Fatalf("List = %v, %d, %v", items, total, err)
	}
	if err := s.Delete(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "first"); !errors.Is(err, links.ErrNotFound) {
		t.Fatalf("Get after delete = %v", err)
	}
	if err := s.Delete(ctx, "first"); !errors.Is(err, links.ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
}

func TestStatsCountsHumansAndFillsDays(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	if _, err := s.Create(ctx, links.Link{Slug: "promo", URL: "https://a.example", CreatedAt: day0}); err != nil {
		t.Fatal(err)
	}
	id, _, _, err := s.Target(ctx, "promo")
	if err != nil {
		t.Fatal(err)
	}
	click := func(at time.Time, ref string, dev links.Device, visitor string) {
		if err := s.RecordClick(ctx, id, Click{At: at, Referrer: ref, Device: dev, Visitor: visitor}); err != nil {
			t.Fatal(err)
		}
	}
	click(day0, "google.com", links.Desktop, "v1")
	click(day0.Add(time.Hour), "google.com", links.Desktop, "v1")
	click(day0.Add(-24*time.Hour), "", links.Mobile, "v2")
	click(day0, "", links.Bot, "b1")
	click(day0.AddDate(0, 0, -40), "old.example", links.Desktop, "v3") // outside a 7-day window

	st, err := s.Stats(ctx, "promo", 7, day0)
	if err != nil {
		t.Fatal(err)
	}
	if st.Clicks != 3 || st.UniqueVisitors != 2 || st.BotHits != 1 {
		t.Fatalf("totals = %+v", st)
	}
	if len(st.Daily) != 7 || st.Daily[6].Date != "2026-03-10" || st.Daily[6].Clicks != 2 || st.Daily[5].Clicks != 1 || st.Daily[0].Clicks != 0 {
		t.Fatalf("daily = %+v", st.Daily)
	}
	if len(st.Referrers) != 2 || st.Referrers[0] != (Count{"google.com", 2}) || st.Referrers[1] != (Count{"(direct)", 1}) {
		t.Fatalf("referrers = %+v", st.Referrers)
	}
	if len(st.Devices) != 2 || st.Devices[0] != (Count{"desktop", 2}) {
		t.Fatalf("devices = %+v", st.Devices)
	}
	l, _ := s.Get(ctx, "promo")
	if l.Clicks != 4 {
		t.Fatalf("all-time human clicks = %d, want 4", l.Clicks)
	}
	if _, err := s.Stats(ctx, "nope", 7, day0); !errors.Is(err, links.ErrNotFound) {
		t.Fatalf("stats for missing slug = %v", err)
	}
}

func TestDeleteRemovesClicks(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	s.Create(ctx, links.Link{Slug: "gone", URL: "https://a.example", CreatedAt: day0})
	id, _, _, _ := s.Target(ctx, "gone")
	s.RecordClick(ctx, id, Click{At: day0, Device: links.Desktop, Visitor: "v"})
	if err := s.Delete(ctx, "gone"); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM clicks`).Scan(&n)
	if n != 0 {
		t.Fatalf("clicks left after delete: %d", n)
	}
}

func TestVisitorIDIsSaltedAndDaily(t *testing.T) {
	s1, s2 := openTemp(t), openTemp(t)
	a := s1.VisitorID("203.0.113.7", "UA", day0)
	if a != s1.VisitorID("203.0.113.7", "UA", day0.Add(time.Hour)) {
		t.Error("same visitor on the same day must hash the same")
	}
	if a == s1.VisitorID("203.0.113.7", "UA", day0.Add(24*time.Hour)) {
		t.Error("hash must change every day")
	}
	if a == s2.VisitorID("203.0.113.7", "UA", day0) {
		t.Error("each database must have its own salt")
	}
}

func TestSaltSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keep.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	a := s.VisitorID("1.2.3.4", "UA", day0)
	s.Close()
	s, err = Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.VisitorID("1.2.3.4", "UA", day0) != a {
		t.Fatal("salt changed after reopening the database")
	}
}
