// Package ratelimit provides a small in-memory fixed-window limiter for
// unauthenticated endpoints.
//
// It exists for one endpoint: login. Password verification is bcrypt, which is
// expensive by design, so an unthrottled login route is both a credential
// brute-force target and a way to burn every CPU the API has. Throttling per
// client address makes both attacks cost time.
//
// The state is per-process and in memory. Behind several API replicas an
// attacker gets one window per replica, which is a weaker guarantee than a
// shared store would give but still bounds the damage; a Redis-backed limiter
// would be the next step if this ever runs multi-replica.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter allows at most limit events per key per window.
type Limiter struct {
	limit  int
	window time.Duration
	// now is injectable so tests do not have to sleep.
	now func() time.Time

	mu      sync.Mutex
	windows map[string]*bucket
	// lastSweep bounds how often expired keys are collected, so a flood of
	// distinct keys cannot grow the map without bound but a normal request
	// also does not pay for a full scan.
	lastSweep time.Time
}

type bucket struct {
	count int
	start time.Time
}

// New returns a Limiter permitting limit events per window per key.
func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		limit:   limit,
		window:  window,
		now:     time.Now,
		windows: make(map[string]*bucket),
	}
}

// Allow records an event for key and reports whether it is within the limit.
// The event is counted either way, so a caller that keeps hammering stays
// blocked for the rest of the window rather than being let through as soon as
// the count would have expired.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)

	w, ok := l.windows[key]
	if !ok || now.Sub(w.start) >= l.window {
		l.windows[key] = &bucket{count: 1, start: now}
		return true
	}

	w.count++
	return w.count <= l.limit
}

// RetryAfter returns how long the caller must wait before key's window resets.
// It is zero when the key is not currently limited.
func (l *Limiter) RetryAfter(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	w, ok := l.windows[key]
	if !ok {
		return 0
	}
	remaining := l.window - l.now().Sub(w.start)
	if remaining < 0 {
		return 0
	}
	return remaining
}

// sweep drops windows that have expired. Callers must hold the mutex.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	l.lastSweep = now
	for k, w := range l.windows {
		if now.Sub(w.start) >= l.window {
			delete(l.windows, k)
		}
	}
}
