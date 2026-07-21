// Package testsupport starts throwaway PostgreSQL containers for integration
// tests. Everything it returns is torn down through t.Cleanup, so a failing
// test never leaks a container.
//
// This package carries no build tag on purpose: a package whose files are all
// excluded by a build constraint breaks `go build ./...` and `go vet ./...`.
// The tests that consume it carry the integration tag instead.
package testsupport

import (
	"context"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	// timescaleImage backs the application's own store, which needs the
	// timescaledb extension for hypertables and continuous aggregates.
	timescaleImage = "timescale/timescaledb:2.17.2-pg16"
	// postgresImage stands in for a monitored target, which needs nothing
	// beyond stock PostgreSQL.
	postgresImage = "postgres:16-alpine"
)

// StartTimescale starts a TimescaleDB container and returns a DSN for it.
func StartTimescale(t *testing.T) string {
	t.Helper()
	return start(t, timescaleImage)
}

// StartPostgres starts a plain PostgreSQL container and returns a DSN for it.
func StartPostgres(t *testing.T) string {
	t.Helper()
	return start(t, postgresImage)
}

func start(t *testing.T, image string) string {
	t.Helper()

	ctx := context.Background()
	container, err := postgres.Run(ctx, image,
		postgres.WithDatabase("pgmon_test"),
		postgres.WithUsername("pgmon"),
		postgres.WithPassword("pgmon"),
		testcontainers.WithWaitStrategy(
			// Postgres restarts once during first-boot initialisation, so a
			// single "ready" line is not enough to connect against.
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(2*time.Minute),
		),
	)
	if err != nil {
		t.Fatalf("start %s: %v", image, err)
	}
	t.Cleanup(func() {
		if err := container.Terminate(context.Background()); err != nil {
			t.Logf("terminate %s: %v", image, err)
		}
	})

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string for %s: %v", image, err)
	}
	return dsn
}
