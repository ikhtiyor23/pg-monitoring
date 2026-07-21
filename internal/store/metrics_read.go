package store

import (
	"context"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
)

// MetricSeries returns a downsampled time series for a (target, metric),
// bucketed into fixed intervals of stepSeconds over [from, to] and ordered
// ascending by time. stepSeconds is clamped to at least 1.
//
// datname selects a single database. An empty datname means "the whole
// cluster": each database is averaged within the bucket and the per-database
// values are then summed, so a per-database metric like db_size yields the
// cluster total. Cluster-wide metrics (which the collector stores with an
// empty datname) are unaffected by the sum, since they only ever have one
// series.
func (s *Store) MetricSeries(ctx context.Context, targetID int64, metric, datname string, from, to time.Time, stepSeconds int) ([]metrics.Point, error) {
	if stepSeconds < 1 {
		stepSeconds = 1
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT bucket, sum(avg_value) AS value
		FROM (
			SELECT time_bucket(make_interval(secs => $5), time) AS bucket,
			       datname,
			       avg(value) AS avg_value
			FROM metric_sample
			WHERE target_id = $1 AND metric = $2
			  AND ($3 = '' OR datname = $3)
			  AND time >= $4 AND time <= $6
			GROUP BY bucket, datname
		) per_database
		GROUP BY bucket
		ORDER BY bucket`,
		targetID, metric, datname, from, stepSeconds, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.Point
	for rows.Next() {
		var p metrics.Point
		if err := rows.Scan(&p.Time, &p.Value); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// LatestSamples returns the most recent sample for each (metric, datname) pair
// recorded for the given target.
func (s *Store) LatestSamples(ctx context.Context, targetID int64) ([]metrics.Sample, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT DISTINCT ON (metric, datname) time, target_id, datname, metric, value
		FROM metric_sample
		WHERE target_id = $1
		ORDER BY metric, datname, time DESC`,
		targetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []metrics.Sample
	for rows.Next() {
		var sample metrics.Sample
		if err := rows.Scan(&sample.Time, &sample.TargetID, &sample.Datname, &sample.Metric, &sample.Value); err != nil {
			return nil, err
		}
		out = append(out, sample)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
