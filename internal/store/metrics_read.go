package store

import (
	"context"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
)

// MetricSeries returns a downsampled time series for one (target, metric,
// datname): the average value bucketed into fixed intervals of stepSeconds
// over [from, to]. stepSeconds is clamped to at least 1. Buckets are ordered
// ascending by time.
func (s *Store) MetricSeries(ctx context.Context, targetID int64, metric, datname string, from, to time.Time, stepSeconds int) ([]metrics.Point, error) {
	if stepSeconds < 1 {
		stepSeconds = 1
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT time_bucket(make_interval(secs => $5), time) AS bucket, avg(value)
		FROM metric_sample
		WHERE target_id = $1 AND metric = $2 AND datname = $3
		  AND time >= $4 AND time <= $6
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
