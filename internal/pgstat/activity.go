package pgstat

import "time"

// ActiveSessionsSQL returns non-idle backend sessions with their current query
// and wait information. Reads pg_stat_activity. Rows without a query_start
// (e.g. some background workers) still return, with a NULL duration.
const ActiveSessionsSQL = `SELECT
    pid,
    datname,
    usename,
    application_name,
    client_addr::text,
    state,
    wait_event_type,
    wait_event,
    backend_type,
    xact_start,
    query_start,
    state_change,
    now() - query_start AS duration,
    query
FROM pg_stat_activity
WHERE state IS DISTINCT FROM 'idle'
ORDER BY duration DESC NULLS LAST`

// ActiveSession is one row of ActiveSessionsSQL. Nullable columns use pointers.
type ActiveSession struct {
	PID             int
	Datname         *string
	Usename         *string
	ApplicationName string
	ClientAddr      *string // inet, cast to text in the query
	State           *string
	WaitEventType   *string
	WaitEvent       *string
	BackendType     string
	XactStart       *time.Time
	QueryStart      *time.Time
	StateChange     *time.Time
	Duration        *time.Duration
	Query           string
}

// CancelBackendSQL asks a backend to abort its current query, leaving the
// session (and its transaction) alive. Takes the pid as $1 and returns whether
// the signal was delivered.
const CancelBackendSQL = `SELECT pg_cancel_backend($1)`

// TerminateBackendSQL disconnects a backend entirely, rolling back its open
// transaction. Takes the pid as $1 and returns whether the signal was
// delivered. Strictly more disruptive than CancelBackendSQL, so callers should
// prefer cancelling first.
const TerminateBackendSQL = `SELECT pg_terminate_backend($1)`
