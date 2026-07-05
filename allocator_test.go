package main

import (
	"path/filepath"
	"testing"
	"time"
)

func fixedNow() time.Time {
	return time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
}

func newTestAllocator(t *testing.T, rng Range) *Allocator {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ports.jsonl")
	a, err := LoadAllocator(path, rng)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	now := fixedNow()
	a.nowFn = func() time.Time { return now }
	return a
}

func TestParseRange(t *testing.T) {
	rng, err := ParseRange("9000-9100")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rng.Start != 9000 || rng.End != 9100 {
		t.Fatalf("got %+v, want 9000-9100", rng)
	}
	if rng.Size() != 101 {
		t.Fatalf("size = %d, want 101", rng.Size())
	}
}

func TestParseRangeRejects(t *testing.T) {
	for _, spec := range []string{"", "9000", "abc-9100", "9100-9000", "0-10", "9000-70000"} {
		if _, err := ParseRange(spec); err == nil {
			t.Errorf("expected %q to fail", spec)
		}
	}
}

func TestReserveWalksUpTheRange(t *testing.T) {
	a := newTestAllocator(t, Range{Start: 9000, End: 9002})
	now := fixedNow()

	first, err := a.Reserve("cron", time.Minute, now)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if first != 9000 {
		t.Fatalf("first = %d, want 9000", first)
	}

	second, err := a.Reserve("worker", time.Minute, now)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if second != 9001 {
		t.Fatalf("second = %d, want 9001", second)
	}

	if err := a.Release(9000); err != nil {
		t.Fatalf("release: %v", err)
	}
	again, err := a.Reserve("nightly", time.Minute, now)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if again != 9000 {
		t.Fatalf("reused = %d, want 9000", again)
	}
}

func TestReserveReclaimsExpiredLeases(t *testing.T) {
	a := newTestAllocator(t, Range{Start: 9000, End: 9000})
	now := fixedNow()

	if _, err := a.Reserve("short", 30*time.Second, now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if _, err := a.Reserve("blocked", time.Minute, now); err == nil {
		t.Fatal("expected the range to be full")
	}

	port, err := a.Reserve("later", time.Minute, now.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("reserve after expiry: %v", err)
	}
	if port != 9000 {
		t.Fatalf("got %d, want 9000", port)
	}
}

func TestReleaseUnknownPortFails(t *testing.T) {
	a := newTestAllocator(t, Range{Start: 9000, End: 9001})
	if err := a.Release(9001); err == nil {
		t.Fatal("expected an error for an unheld port")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	a := newTestAllocator(t, Range{Start: 9000, End: 9005})
	now := fixedNow()

	if _, err := a.Reserve("cron", time.Hour, now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if _, err := a.Reserve("worker", time.Hour, now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := a.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	reloaded, err := LoadAllocator(a.path, a.rng)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	got := reloaded.List(now)
	if len(got) != 2 {
		t.Fatalf("got %d reservations, want 2", len(got))
	}
	if got[0].Port != 9000 || got[0].Owner != "cron" {
		t.Fatalf("unexpected first reservation: %+v", got[0])
	}
}
