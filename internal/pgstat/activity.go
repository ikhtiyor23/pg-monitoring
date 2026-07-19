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
    client_addr,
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
	ClientAddr      *string // inet rendered as text by the caller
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
