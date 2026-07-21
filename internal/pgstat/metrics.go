package pgstat

// DatabaseMetricsSQL returns per-database cluster metrics.
// Reads pg_stat_database joined with pg_database_size() for on-disk size.
// Only real databases are returned (datname is NULL for the shared/global row).
const DatabaseMetricsSQL = `SELECT
    d.datname,
    d.numbackends,
    d.xact_commit,
    d.xact_rollback,
    d.blks_read,
    d.blks_hit,
    d.tup_returned,
    d.tup_fetched,
    d.tup_inserted,
    d.tup_updated,
    d.tup_deleted,
    d.deadlocks,
    d.temp_files,
    d.temp_bytes,
    pg_database_size(d.datname) AS size_bytes
FROM pg_stat_database d
WHERE d.datname IS NOT NULL
ORDER BY d.datname`

// DatabaseMetrics is one row of DatabaseMetricsSQL.
type DatabaseMetrics struct {
	Datname      string
	NumBackends  int64
	XactCommit   int64
	XactRollback int64
	BlksRead     int64
	BlksHit      int64
	TupReturned  int64
	TupFetched   int64
	TupInserted  int64
	TupUpdated   int64
	TupDeleted   int64
	Deadlocks    int64
	TempFiles    int64
	TempBytes    int64
	SizeBytes    int64
}

// ConnectionsByStateSQL aggregates current backends by state.
// Reads pg_stat_activity. NULL state (e.g. background workers) is excluded.
const ConnectionsByStateSQL = `SELECT
    COALESCE(state, 'unknown') AS state,
    count(*) AS count
FROM pg_stat_activity
WHERE state IS NOT NULL
GROUP BY state
ORDER BY count DESC`

// ConnectionsByState is one row of ConnectionsByStateSQL.
type ConnectionsByState struct {
	State string
	Count int64
}

// CheckpointMetrics is one row of the SQL returned by CheckpointerSQL.
// Column semantics are normalized across versions: on PG17+ the values come
// from pg_stat_checkpointer, on older versions from pg_stat_bgwriter. The
// struct field names use the modern (PG17) vocabulary.
type CheckpointMetrics struct {
	NumTimed       int64   // PG17 num_timed        / <=16 checkpoints_timed
	NumRequested   int64   // PG17 num_requested    / <=16 checkpoints_req
	WriteTime      float64 // PG17 write_time       / <=16 checkpoint_write_time (ms)
	SyncTime       float64 // PG17 sync_time        / <=16 checkpoint_sync_time (ms)
	BuffersWritten int64   // PG17 buffers_written  / <=16 buffers_checkpoint
}

// checkpointerSQLv17 reads pg_stat_checkpointer (introduced in PG17), where the
// checkpoint counters were split out of pg_stat_bgwriter.
const checkpointerSQLv17 = `SELECT
    num_timed,
    num_requested,
    write_time,
    sync_time,
    buffers_written
FROM pg_stat_checkpointer`

// checkpointerSQLlegacy reads pg_stat_bgwriter, which held the checkpoint
// counters on PG16 and earlier. Columns are aliased to the modern names so the
// caller scans into CheckpointMetrics uniformly.
const checkpointerSQLlegacy = `SELECT
    checkpoints_timed      AS num_timed,
    checkpoints_req        AS num_requested,
    checkpoint_write_time  AS write_time,
    checkpoint_sync_time   AS sync_time,
    buffers_checkpoint     AS buffers_written
FROM pg_stat_bgwriter`

// CheckpointerSQL returns the appropriate checkpoint-metrics query for the given
// server version. PG17+ (>=170000) uses pg_stat_checkpointer; older versions
// fall back to pg_stat_bgwriter. Both produce columns matching CheckpointMetrics.
func CheckpointerSQL(serverVersionNum int) string {
	if AtLeast(serverVersionNum, 17) {
		return checkpointerSQLv17
	}
	return checkpointerSQLlegacy
}
