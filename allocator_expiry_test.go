package main

import (
	"testing"
	"time"
)

func TestListHidesExpiredLeases(t *testing.T) {
	a := newTestAllocator(t, Range{Start: 9000, End: 9001})
	now := fixedNow()

	if _, err := a.Reserve("short", 10*time.Second, now); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	live, err := a.Reserve("long", time.Hour, now)
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if live != 9001 {
		t.Fatalf("got port %d, want 9001", live)
	}

	got := a.List(now.Add(time.Minute))
	if len(got) != 1 || got[0].Port != 9001 {
		t.Fatalf("unexpected list: %+v", got)
	}
}
