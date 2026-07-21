package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
)

// InsertSamples bulk-inserts samples into metric_sample using pgx CopyFrom.
// It is a no-op for an empty slice.
func (s *Store) InsertSamples(ctx context.Context, samples []metrics.Sample) error {
	if len(samples) == 0 {
		return nil
	}

	rows := make([][]any, len(samples))
	for i, sm := range samples {
		rows[i] = []any{sm.Time, sm.TargetID, sm.Datname, sm.Metric, sm.Value}
	}

	_, err := s.Pool.CopyFrom(
		ctx,
		pgx.Identifier{"metric_sample"},
		[]string{"time", "target_id", "datname", "metric", "value"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("insert %d metric samples: %w", len(samples), err)
	}
	return nil
}
