package pgstat

// HealthSnapshotSQL gathers, in one round trip, the handful of cluster-wide
// numbers the health score is derived from. Every value is cluster-scoped (not
// limited to the connected database) so the score does not change depending on
// which database the target's DSN points at.
//
// Reads pg_stat_database (cache hits, deadlocks), pg_stat_activity (backend
// count and lock waits), pg_database (frozen xid age) and pg_settings
// (max_connections, autovacuum_freeze_max_age).
const HealthSnapshotSQL = `SELECT
    COALESCE(sum(d.blks_hit), 0)                                   AS blks_hit,
    COALESCE(sum(d.blks_read), 0)                                  AS blks_read,
    COALESCE(sum(d.deadlocks), 0)                                  AS deadlocks,
    (SELECT count(*) FROM pg_stat_activity)                        AS backends,
    current_setting('max_connections')::bigint                     AS max_connections,
    (SELECT COALESCE(max(age(datfrozenxid)), 0) FROM pg_database)   AS max_frozen_xid_age,
    current_setting('autovacuum_freeze_max_age')::bigint           AS autovacuum_freeze_max_age,
    (SELECT count(*) FROM pg_stat_activity a
      WHERE cardinality(pg_blocking_pids(a.pid)) > 0)              AS blocked_backends
FROM pg_stat_database d`

// HealthSnapshot is the single row of HealthSnapshotSQL: the raw inputs to
// HealthScore.
type HealthSnapshot struct {
	BlksHit                int64
	BlksRead               int64
	Deadlocks              int64
	Backends               int64
	MaxConnections         int64
	MaxFrozenXIDAge        int64
	AutovacuumFreezeMaxAge int64
	BlockedBackends        int64
}

// HealthStatus is a per-check verdict.
type HealthStatus string

const (
	HealthOK   HealthStatus = "ok"
	HealthWarn HealthStatus = "warn"
	HealthCrit HealthStatus = "crit"
)

// Penalties subtracted from the starting score of 100 for each non-OK check.
const (
	warnPenalty = 10
	critPenalty = 30
)

// Thresholds for the individual checks. Each is the ratio (or count) at which
// the check crosses into warn or crit.
const (
	cacheHitWarnBelow = 0.95
	cacheHitCritBelow = 0.90

	connUtilWarnAbove = 0.80
	connUtilCritAbove = 0.90

	xidAgeWarnAbove = 0.50
	xidAgeCritAbove = 0.80

	blockedWarnAtLeast = 1
	blockedCritAtLeast = 5
)

// HealthCheck is one named component of the overall health verdict. Value is
// the measured quantity the status was derived from (a ratio for the ratio
// checks, a count for the count checks), carried through so the UI can show the
// number next to the verdict.
type HealthCheck struct {
	Name    string       `json:"name"`
	Status  HealthStatus `json:"status"`
	Value   float64      `json:"value"`
	Message string       `json:"message"`
}

// HealthReport is the overall verdict: a 0-100 score plus the checks that
// produced it.
type HealthReport struct {
	Score  int           `json:"score"`
	Status HealthStatus  `json:"status"`
	Checks []HealthCheck `json:"checks"`
}

// HealthScore turns a snapshot into a report. It is pure and deterministic:
// checks always appear in the same order, the score starts at 100 and loses
// warnPenalty/critPenalty per failing check (floored at 0), and the overall
// status is the worst individual status.
//
// Checks whose denominator is missing (no I/O recorded yet, max_connections or
// autovacuum_freeze_max_age unreadable) are reported as OK rather than guessed
// at, because a division by zero says nothing about the server's health.
func HealthScore(s HealthSnapshot) HealthReport {
	checks := []HealthCheck{
		cacheHitCheck(s),
		connUtilCheck(s),
		xidAgeCheck(s),
		blockedCheck(s),
	}

	score := 100
	worst := HealthOK
	for _, c := range checks {
		switch c.Status {
		case HealthWarn:
			score -= warnPenalty
			if worst == HealthOK {
				worst = HealthWarn
			}
		case HealthCrit:
			score -= critPenalty
			worst = HealthCrit
		}
	}
	if score < 0 {
		score = 0
	}

	return HealthReport{Score: score, Status: worst, Checks: checks}
}

// cacheHitCheck measures the shared buffer hit ratio across all databases. A
// low ratio means most reads miss the buffer cache and fall through to the OS.
func cacheHitCheck(s HealthSnapshot) HealthCheck {
	total := s.BlksHit + s.BlksRead
	if total == 0 {
		return HealthCheck{Name: "cache_hit_ratio", Status: HealthOK, Value: 0,
			Message: "no block reads recorded yet"}
	}
	ratio := float64(s.BlksHit) / float64(total)

	status := HealthOK
	switch {
	case ratio < cacheHitCritBelow:
		status = HealthCrit
	case ratio < cacheHitWarnBelow:
		status = HealthWarn
	}
	return HealthCheck{Name: "cache_hit_ratio", Status: status, Value: ratio,
		Message: "fraction of block reads served from shared buffers"}
}

// connUtilCheck measures how much of max_connections is in use. Running near
// the limit risks refusing new connections outright.
func connUtilCheck(s HealthSnapshot) HealthCheck {
	if s.MaxConnections <= 0 {
		return HealthCheck{Name: "connection_utilization", Status: HealthOK, Value: 0,
			Message: "max_connections unavailable"}
	}
	ratio := float64(s.Backends) / float64(s.MaxConnections)

	status := HealthOK
	switch {
	case ratio > connUtilCritAbove:
		status = HealthCrit
	case ratio > connUtilWarnAbove:
		status = HealthWarn
	}
	return HealthCheck{Name: "connection_utilization", Status: status, Value: ratio,
		Message: "backends in use as a fraction of max_connections"}
}

// xidAgeCheck measures the oldest database's frozen-xid age against
// autovacuum_freeze_max_age. Approaching the limit means autovacuum is losing
// the race against transaction id wraparound.
func xidAgeCheck(s HealthSnapshot) HealthCheck {
	if s.AutovacuumFreezeMaxAge <= 0 {
		return HealthCheck{Name: "xid_wraparound", Status: HealthOK, Value: 0,
			Message: "autovacuum_freeze_max_age unavailable"}
	}
	ratio := float64(s.MaxFrozenXIDAge) / float64(s.AutovacuumFreezeMaxAge)

	status := HealthOK
	switch {
	case ratio > xidAgeCritAbove:
		status = HealthCrit
	case ratio > xidAgeWarnAbove:
		status = HealthWarn
	}
	return HealthCheck{Name: "xid_wraparound", Status: status, Value: ratio,
		Message: "oldest frozen xid age as a fraction of autovacuum_freeze_max_age"}
}

// blockedCheck counts backends currently waiting on a lock held by another
// backend. Any sustained lock waiting is worth surfacing.
func blockedCheck(s HealthSnapshot) HealthCheck {
	status := HealthOK
	switch {
	case s.BlockedBackends >= blockedCritAtLeast:
		status = HealthCrit
	case s.BlockedBackends >= blockedWarnAtLeast:
		status = HealthWarn
	}
	return HealthCheck{Name: "blocked_backends", Status: status, Value: float64(s.BlockedBackends),
		Message: "backends currently waiting on a lock"}
}
