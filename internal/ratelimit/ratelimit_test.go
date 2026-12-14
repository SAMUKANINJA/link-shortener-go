package ratelimit

import (
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

func TestBurstThenRefill(t *testing.T) {
	c := &clock{t: time.Unix(1_700_000_000, 0)}
	l := NewWithClock(60, 3, c.now) // 1 token per second, burst 3

	for i := range 3 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("request %d should pass", i+1)
		}
	}
	ok, wait := l.Allow("a")
	if ok {
		t.Fatal("4th request should be limited")
	}
	if wait <= 0 || wait > time.Second {
		t.Fatalf("wait = %v, want (0, 1s]", wait)
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("another key has its own bucket")
	}
	c.add(time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("one token should refill after 1s")
	}
}

func TestIdleBucketsAreDropped(t *testing.T) {
	c := &clock{t: time.Unix(1_700_000_000, 0)}
	l := NewWithClock(60, 5, c.now)
	l.Allow("a")
	l.Allow("b")
	c.add(2 * time.Minute)
	l.Allow("c")
	if got := l.Len(); got != 1 {
		t.Fatalf("tracked keys = %d, want 1", got)
	}
}
