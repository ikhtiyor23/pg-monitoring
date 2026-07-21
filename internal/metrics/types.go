// Package metrics defines the shared vocabulary for the monitoring pipeline:
// the sample/point types written by the collector and read by the API, plus
// the canonical metric names and whether each is a cumulative counter or an
// instantaneous gauge.
package metrics

import "time"

// Sample is one scraped value for a (target, database, metric) at a moment.
// Datname is "" for cluster-wide metrics.
type Sample struct {
	Time     time.Time `json:"time"`
	TargetID int64     `json:"target_id"`
	Datname  string    `json:"datname"`
	Metric   string    `json:"metric"`
	Value    float64   `json:"value"`
}

// SelfTargetID is the reserved target_id under which the application stores
// metrics about itself. targets.id is GENERATED ALWAYS AS IDENTITY and starts
// at 1, so 0 can never belong to a monitored target.
const SelfTargetID int64 = 0

// Point is one value in a time series returned to the UI.
type Point struct {
	Time  time.Time `json:"time"`
	Value float64   `json:"value"`
}

// Kind distinguishes cumulative counters (rate = derivative) from gauges
// (plotted as-is). The UI uses this to decide whether to differentiate.
type Kind string

const (
	Counter Kind = "counter"
	Gauge   Kind = "gauge"
)

// Canonical metric names. The collector emits these; the API and UI read them.
const (
	// pg_stat_database, cumulative counters.
	XactCommit   = "xact_commit"
	XactRollback = "xact_rollback"
	BlksHit      = "blks_hit"
	BlksRead     = "blks_read"
	TupReturned  = "tup_returned"
	TupFetched   = "tup_fetched"
	TupInserted  = "tup_inserted"
	TupUpdated   = "tup_updated"
	TupDeleted   = "tup_deleted"
	Deadlocks    = "deadlocks"
	TempFiles    = "temp_files"
	TempBytes    = "temp_bytes"

	// pg_stat_database / pg_database_size, gauges.
	NumBackends = "numbackends"
	DBSize      = "db_size"

	// Connections by state: metric name is ConnPrefix + state (e.g. "conn_active").
	// Datname is "" (cluster-wide).
	ConnPrefix = "conn_"

	// Checkpointer (pg_stat_checkpointer on PG17+, pg_stat_bgwriter earlier),
	// normalized names. Datname is "".
	CheckpointsTimed    = "checkpoints_timed"
	CheckpointsReq      = "checkpoints_req"
	BuffersWritten      = "buffers_written"
	CheckpointWriteTime = "checkpoint_write_time"
	CheckpointSyncTime  = "checkpoint_sync_time"
)

// Kinds maps each fixed metric name to its Kind. Connection-state metrics
// (ConnPrefix + state) are always gauges; callers should treat any name with
// the ConnPrefix as a gauge.
var Kinds = map[string]Kind{
	XactCommit:          Counter,
	XactRollback:        Counter,
	BlksHit:             Counter,
	BlksRead:            Counter,
	TupReturned:         Counter,
	TupFetched:          Counter,
	TupInserted:         Counter,
	TupUpdated:          Counter,
	TupDeleted:          Counter,
	Deadlocks:           Counter,
	TempFiles:           Counter,
	TempBytes:           Counter,
	NumBackends:         Gauge,
	DBSize:              Gauge,
	CheckpointsTimed:    Counter,
	CheckpointsReq:      Counter,
	BuffersWritten:      Counter,
	CheckpointWriteTime: Counter,
	CheckpointSyncTime:  Counter,
}

// KindOf returns the Kind for a metric name, treating any connection-state
// metric (ConnPrefix...) as a gauge and defaulting unknown names to Gauge.
func KindOf(metric string) Kind {
	if k, ok := Kinds[metric]; ok {
		return k
	}
	return Gauge
}
