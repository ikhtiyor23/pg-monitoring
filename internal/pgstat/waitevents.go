package pgstat

// WaitEventsSQL aggregates currently-waiting backends by wait event. Reads
// pg_stat_activity, grouping by (wait_event_type, wait_event) and excluding
// backends that are not waiting (wait_event_type IS NULL).
//
// PG17 note: the pg_wait_events catalog (new in PG17) can be LEFT JOINed on
// (type, name) to attach human-readable descriptions to each wait event, e.g.
//
//	LEFT JOIN pg_wait_events w
//	  ON w.type = a.wait_event_type AND w.name = a.wait_event
const WaitEventsSQL = `SELECT
    wait_event_type,
    wait_event,
    count(*) AS count
FROM pg_stat_activity
WHERE wait_event_type IS NOT NULL
GROUP BY wait_event_type, wait_event
ORDER BY count DESC`

// WaitEvent is one row of WaitEventsSQL.
type WaitEvent struct {
	WaitEventType string
	WaitEvent     string
	Count         int64
}
