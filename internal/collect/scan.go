// Package collect implements the collector's metric-scraping logic: detecting a
// target's PostgreSQL version, scraping the version-aware SQL catalog from
// internal/pgstat, and scheduling per-target scrape workers.
package collect

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgstat"
)

// DetectVersion returns the numeric server version (e.g. 170004 for 17.4) of the
// target reachable through pool, by running pgstat.VersionNumSQL.
func DetectVersion(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var num int
	if err := pool.QueryRow(ctx, pgstat.VersionNumSQL).Scan(&num); err != nil {
		return 0, fmt.Errorf("detect server version: %w", err)
	}
	return num, nil
}

// ScrapeMetrics runs the three metric queries against the target reachable via
// pool and flattens their rows into a single slice of metrics.Sample stamped
// with now and targetID.
//
// It emits, per database row from pgstat.DatabaseMetricsSQL, one sample per
// counter/gauge column (Datname set to the row's datname); per row from
// pgstat.ConnectionsByStateSQL, one gauge sample metrics.ConnPrefix+state
// (Datname ""); and from pgstat.CheckpointerSQL, the normalized checkpoint
// samples (Datname ""). A fatal query failure returns the samples gathered so
// far together with the error.
func ScrapeMetrics(ctx context.Context, pool *pgxpool.Pool, targetID int64, serverVersionNum int, now time.Time) ([]metrics.Sample, error) {
	out := make([]metrics.Sample, 0, 64)

	// --- Per-database metrics (pg_stat_database + pg_database_size). ---
	dbRows, err := pool.Query(ctx, pgstat.DatabaseMetricsSQL)
	if err != nil {
		return out, fmt.Errorf("query database metrics: %w", err)
	}
	for dbRows.Next() {
		var m pgstat.DatabaseMetrics
		if err := dbRows.Scan(
			&m.Datname,
			&m.NumBackends,
			&m.XactCommit,
			&m.XactRollback,
			&m.BlksRead,
			&m.BlksHit,
			&m.TupReturned,
			&m.TupFetched,
			&m.TupInserted,
			&m.TupUpdated,
			&m.TupDeleted,
			&m.Deadlocks,
			&m.TempFiles,
			&m.TempBytes,
			&m.SizeBytes,
		); err != nil {
			dbRows.Close()
			return out, fmt.Errorf("scan database metrics: %w", err)
		}
		// Column order mirrors DatabaseMetricsSQL exactly.
		out = append(out,
			sample(now, targetID, m.Datname, metrics.NumBackends, float64(m.NumBackends)),
			sample(now, targetID, m.Datname, metrics.XactCommit, float64(m.XactCommit)),
			sample(now, targetID, m.Datname, metrics.XactRollback, float64(m.XactRollback)),
			sample(now, targetID, m.Datname, metrics.BlksRead, float64(m.BlksRead)),
			sample(now, targetID, m.Datname, metrics.BlksHit, float64(m.BlksHit)),
			sample(now, targetID, m.Datname, metrics.TupReturned, float64(m.TupReturned)),
			sample(now, targetID, m.Datname, metrics.TupFetched, float64(m.TupFetched)),
			sample(now, targetID, m.Datname, metrics.TupInserted, float64(m.TupInserted)),
			sample(now, targetID, m.Datname, metrics.TupUpdated, float64(m.TupUpdated)),
			sample(now, targetID, m.Datname, metrics.TupDeleted, float64(m.TupDeleted)),
			sample(now, targetID, m.Datname, metrics.Deadlocks, float64(m.Deadlocks)),
			sample(now, targetID, m.Datname, metrics.TempFiles, float64(m.TempFiles)),
			sample(now, targetID, m.Datname, metrics.TempBytes, float64(m.TempBytes)),
			sample(now, targetID, m.Datname, metrics.DBSize, float64(m.SizeBytes)),
		)
	}
	if err := dbRows.Err(); err != nil {
		dbRows.Close()
		return out, fmt.Errorf("iterate database metrics: %w", err)
	}
	dbRows.Close()

	// --- Connections by state (pg_stat_activity), cluster-wide gauges. ---
	connRows, err := pool.Query(ctx, pgstat.ConnectionsByStateSQL)
	if err != nil {
		return out, fmt.Errorf("query connections by state: %w", err)
	}
	for connRows.Next() {
		var c pgstat.ConnectionsByState
		if err := connRows.Scan(&c.State, &c.Count); err != nil {
			connRows.Close()
			return out, fmt.Errorf("scan connections by state: %w", err)
		}
		out = append(out, sample(now, targetID, "", ConnMetric(c.State), float64(c.Count)))
	}
	if err := connRows.Err(); err != nil {
		connRows.Close()
		return out, fmt.Errorf("iterate connections by state: %w", err)
	}
	connRows.Close()

	// --- Checkpointer (pg_stat_checkpointer / pg_stat_bgwriter), cluster-wide. ---
	var cp pgstat.CheckpointMetrics
	if err := pool.QueryRow(ctx, pgstat.CheckpointerSQL(serverVersionNum)).Scan(
		&cp.NumTimed,
		&cp.NumRequested,
		&cp.WriteTime,
		&cp.SyncTime,
		&cp.BuffersWritten,
	); err != nil {
		return out, fmt.Errorf("scan checkpointer metrics: %w", err)
	}
	out = append(out,
		sample(now, targetID, "", metrics.CheckpointsTimed, float64(cp.NumTimed)),
		sample(now, targetID, "", metrics.CheckpointsReq, float64(cp.NumRequested)),
		sample(now, targetID, "", metrics.CheckpointWriteTime, cp.WriteTime),
		sample(now, targetID, "", metrics.CheckpointSyncTime, cp.SyncTime),
		sample(now, targetID, "", metrics.BuffersWritten, float64(cp.BuffersWritten)),
	)

	return out, nil
}

// ConnMetric maps a pg_stat_activity state to its canonical connection metric
// name (metrics.ConnPrefix + state). An empty state is labeled "unknown" so the
// result is always a valid, non-empty metric name.
func ConnMetric(state string) string {
	if state == "" {
		state = "unknown"
	}
	return metrics.ConnPrefix + state
}

// sample is a small constructor to keep ScrapeMetrics readable.
func sample(now time.Time, targetID int64, datname, metric string, value float64) metrics.Sample {
	return metrics.Sample{
		Time:     now,
		TargetID: targetID,
		Datname:  datname,
		Metric:   metric,
		Value:    value,
	}
}
