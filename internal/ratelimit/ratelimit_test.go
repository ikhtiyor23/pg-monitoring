package ratelimit

import (
	"testing"
	"time"
)

// newAt returns a limiter whose clock the test controls.
func newAt(limit int, window time.Duration, clock *time.Time) *Limiter {
	l := New(limit, window)
	l.now = func() time.Time { return *clock }
	return l
}

func TestAllowsUpToLimitThenBlocks(t *testing.T) {
	now := time.Unix(0, 0)
	l := newAt(3, time.Minute, &now)

	for i := 1; i <= 3; i++ {
		if !l.Allow("1.2.3.4") {
			t.Fatalf("attempt %d was blocked, want allowed", i)
		}
	}
	if l.Allow("1.2.3.4") {
		t.Error("attempt 4 was allowed, want blocked")
	}
}

func TestKeysAreIndependent(t *testing.T) {
	now := time.Unix(0, 0)
	l := newAt(1, time.Minute, &now)

	if !l.Allow("a") {
		t.Fatal("first key blocked")
	}
	if !l.Allow("b") {
		t.Error("second key blocked; keys must not share a window")
	}
	if l.Allow("a") {
		t.Error("first key allowed twice")
	}
}

func TestWindowResets(t *testing.T) {
	now := time.Unix(0, 0)
	l := newAt(1, time.Minute, &now)

	if !l.Allow("k") {
		t.Fatal("first attempt blocked")
	}
	if l.Allow("k") {
		t.Fatal("second attempt in the same window allowed")
	}

	now = now.Add(time.Minute)
	if !l.Allow("k") {
		t.Error("attempt after the window elapsed was blocked")
	}
}

func TestContinuedAttemptsStayBlockedWithinWindow(t *testing.T) {
	now := time.Unix(0, 0)
	l := newAt(1, time.Minute, &now)

	l.Allow("k")
	// Keep hammering just short of the window boundary. Every one of these
	// must be refused: counting blocked attempts is what stops an attacker
	// from pacing themselves to the edge of the limit.
	for i := 0; i < 5; i++ {
		now = now.Add(10 * time.Second)
		if l.Allow("k") {
			t.Fatalf("attempt at +%ds was allowed", (i+1)*10)
		}
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Unix(0, 0)
	l := newAt(1, time.Minute, &now)

	if got := l.RetryAfter("unknown"); got != 0 {
		t.Errorf("RetryAfter(unknown) = %v, want 0", got)
	}

	l.Allow("k")
	now = now.Add(20 * time.Second)
	if got := l.RetryAfter("k"); got != 40*time.Second {
		t.Errorf("RetryAfter = %v, want 40s", got)
	}

	now = now.Add(2 * time.Minute)
	if got := l.RetryAfter("k"); got != 0 {
		t.Errorf("RetryAfter after expiry = %v, want 0", got)
	}
}

func TestSweepEvictsExpiredKeys(t *testing.T) {
	now := time.Unix(0, 0)
	l := newAt(1, time.Minute, &now)

	for _, k := range []string{"a", "b", "c"} {
		l.Allow(k)
	}
	if len(l.windows) != 3 {
		t.Fatalf("windows = %d, want 3", len(l.windows))
	}

	// One later call past the window must collect the stale entries rather
	// than letting the map grow for every address ever seen.
	now = now.Add(2 * time.Minute)
	l.Allow("d")

	if _, ok := l.windows["a"]; ok {
		t.Error("expired key 'a' was not swept")
	}
	if len(l.windows) != 1 {
		t.Errorf("windows = %d after sweep, want 1", len(l.windows))
	}
}
