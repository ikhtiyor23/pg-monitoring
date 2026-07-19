package pgstat

// TopStatementsSQL returns the top-N statements by cumulative execution time.
// Reads the pg_stat_statements extension view. Takes one parameter ($1) = LIMIT.
// Requires the pg_stat_statements extension to be created on the target.
const TopStatementsSQL = `SELECT
    queryid,
    query,
    calls,
    total_exec_time,
    mean_exec_time,
    rows,
    shared_blks_hit,
    shared_blks_read
FROM pg_stat_statements
ORDER BY total_exec_time DESC
LIMIT $1`

// StatementsResetSQL discards all statistics gathered by pg_stat_statements.
const StatementsResetSQL = "SELECT pg_stat_statements_reset()"

// Statement is one row of TopStatementsSQL.
// QueryID is nullable in pg_stat_statements, hence *int64.
type Statement struct {
	QueryID        *int64
	Query          string
	Calls          int64
	TotalExecTime  float64
	MeanExecTime   float64
	Rows           int64
	SharedBlksHit  int64
	SharedBlksRead int64
}
