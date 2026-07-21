package metricshttp

import (
	"net/url"
	"testing"
	"time"
)

func TestParseRangeDefaults(t *testing.T) {
	before := time.Now().UTC()
	from, to, step, err := parseRange(url.Values{})
	after := time.Now().UTC()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if step != defaultStepSeconds {
		t.Errorf("step = %d, want %d", step, defaultStepSeconds)
	}
	// to should default to ~now.
	if to.Before(before) || to.After(after) {
		t.Errorf("to = %v, want within [%v, %v]", to, before, after)
	}
	// from should default to ~now-1h.
	gap := to.Sub(from)
	if d := gap - defaultWindow; d < -time.Second || d > time.Second {
		t.Errorf("from/to gap = %v, want ~%v", gap, defaultWindow)
	}
}

func TestParseRangeExplicit(t *testing.T) {
	q := url.Values{}
	q.Set("from", "2026-01-01T00:00:00Z")
	q.Set("to", "2026-01-01T01:00:00Z")
	q.Set("step", "30")

	from, to, step, err := parseRange(q)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantFrom := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	wantTo := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	if !from.Equal(wantFrom) {
		t.Errorf("from = %v, want %v", from, wantFrom)
	}
	if !to.Equal(wantTo) {
		t.Errorf("to = %v, want %v", to, wantTo)
	}
	if step != 30 {
		t.Errorf("step = %d, want 30", step)
	}
}

func TestParseRangeBadStep(t *testing.T) {
	q := url.Values{}
	q.Set("step", "abc")
	if _, _, _, err := parseRange(q); err == nil {
		t.Fatal("expected error for non-integer step, got nil")
	}
}

func TestParseRangeBadTimestamp(t *testing.T) {
	q := url.Values{}
	q.Set("from", "not-a-time")
	if _, _, _, err := parseRange(q); err == nil {
		t.Fatal("expected error for malformed from, got nil")
	}
}
