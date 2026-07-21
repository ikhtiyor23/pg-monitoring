package collect

import "time"

const (
	// MaxBackoff caps the retry delay. A target that has been down for an hour
	// should still be probed every few minutes, so recovery is noticed
	// promptly rather than after another doubling.
	MaxBackoff = 5 * time.Minute

	// DownAfter is how long without a successful scrape before a target is
	// called down rather than degraded.
	DownAfter = 5 * time.Minute

	// VersionRefreshEvery is how many successful scrapes pass before the
	// server version is re-detected. Detecting once and never again means a
	// target upgraded from 15 to 16 keeps being scraped with 15's queries
	// until someone restarts the collector.
	VersionRefreshEvery = 100
)

// BackoffDelay returns how long to wait before the next scrape attempt.
// failures is the count of consecutive failures so far, so zero yields the
// configured interval. jitter must be in [0,1] and spreads the result by ±20%
// so that many targets failing at once do not retry in lockstep.
func BackoffDelay(base time.Duration, failures int, jitter float64) time.Duration {
	if base <= 0 {
		base = time.Second
	}
	delay := base
	for i := 0; i < failures && delay < MaxBackoff; i++ {
		delay *= 2
	}
	if delay > MaxBackoff {
		delay = MaxBackoff
	}

	// Map jitter from [0,1] onto a multiplier in [0.8, 1.2].
	scaled := time.Duration(float64(delay) * (0.8 + 0.4*jitter))
	if scaled <= 0 {
		return time.Second
	}
	return scaled
}

// DeriveStatus classifies a target from its failure count and last success.
// A target that has never succeeded is down as soon as it has failed once;
// before any attempt has been made it is reported as up, because "we have not
// looked yet" is not evidence of a problem.
func DeriveStatus(failures int, lastSuccess time.Time, now time.Time) string {
	if failures == 0 {
		return "up"
	}
	if lastSuccess.IsZero() || now.Sub(lastSuccess) >= DownAfter {
		return "down"
	}
	return "degraded"
}
