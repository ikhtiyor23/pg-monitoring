package collect

import (
	"testing"
	"time"
)

func TestBackoffDelayDoublesPerFailure(t *testing.T) {
	base := 15 * time.Second
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{0, 15 * time.Second},
		{1, 30 * time.Second},
		{2, 60 * time.Second},
		{3, 120 * time.Second},
	}
	for _, c := range cases {
		// jitter 0.5 is the midpoint of the jitter range and leaves the
		// nominal delay unchanged, which is what makes these numbers exact.
		if got := BackoffDelay(base, c.failures, 0.5); got != c.want {
			t.Errorf("BackoffDelay(15s, %d, 0.5) = %v, want %v", c.failures, got, c.want)
		}
	}
}

func TestBackoffDelayIsCapped(t *testing.T) {
	if got := BackoffDelay(15*time.Second, 20, 0.5); got != MaxBackoff {
		t.Fatalf("BackoffDelay with 20 failures = %v, want the %v cap", got, MaxBackoff)
	}
}

func TestBackoffDelayAppliesJitter(t *testing.T) {
	base := 100 * time.Second

	low := BackoffDelay(base, 0, 0)
	high := BackoffDelay(base, 0, 1)
	if low != 80*time.Second {
		t.Errorf("jitter 0 = %v, want 80s (-20%%)", low)
	}
	if high != 120*time.Second {
		t.Errorf("jitter 1 = %v, want 120s (+20%%)", high)
	}
}

func TestBackoffDelayNeverReturnsZero(t *testing.T) {
	if got := BackoffDelay(0, 0, 0); got <= 0 {
		t.Fatalf("BackoffDelay(0,0,0) = %v, want a positive duration", got)
	}
}

func TestDeriveStatus(t *testing.T) {
	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name        string
		failures    int
		lastSuccess time.Time
		want        string
	}{
		{"healthy", 0, now.Add(-10 * time.Second), "up"},
		{"one recent failure", 1, now.Add(-30 * time.Second), "degraded"},
		{"failing beyond the window", 3, now.Add(-10 * time.Minute), "down"},
		{"never succeeded", 1, time.Time{}, "down"},
		{"never succeeded, no failures yet", 0, time.Time{}, "up"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DeriveStatus(c.failures, c.lastSuccess, now); got != c.want {
				t.Fatalf("DeriveStatus(%d, %v) = %q, want %q", c.failures, c.lastSuccess, got, c.want)
			}
		})
	}
}
