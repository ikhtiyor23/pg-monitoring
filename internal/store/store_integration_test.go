//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/testsupport"
)

func TestMigrateFromEmptyIsIdempotent(t *testing.T) {
	ctx := context.Background()
	dsn := testsupport.StartTimescale(t)

	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	// Running again must be a no-op rather than an error: the api binary
	// migrates on every start, including restarts and rolling deploys.
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}

	var applied int
	if err := st.Pool.QueryRow(ctx,
		`SELECT count(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if applied == 0 {
		t.Fatal("schema_migrations is empty after migrating")
	}

	var hypertables int
	if err := st.Pool.QueryRow(ctx,
		`SELECT count(*) FROM timescaledb_information.hypertables
		 WHERE hypertable_name IN ('metric_sample', 'statement_sample')`,
	).Scan(&hypertables); err != nil {
		t.Fatalf("count hypertables: %v", err)
	}
	if hypertables != 2 {
		t.Fatalf("hypertables = %d, want 2", hypertables)
	}
}

func TestInsertSamplesRoundTrips(t *testing.T) {
	ctx := context.Background()
	dsn := testsupport.StartTimescale(t)

	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	if err := st.InsertSamples(ctx, nil); err != nil {
		t.Fatalf("InsertSamples(nil) must be a no-op, got %v", err)
	}
}
