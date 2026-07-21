//go:build integration

package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
	"github.com/ikhtiyor23/pg-monitoring/internal/testsupport"
)

// newMigratedStore opens and migrates a throwaway store.
func newMigratedStore(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()

	st, err := store.Open(ctx, testsupport.StartTimescale(t))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

// newTarget inserts a target row and returns its id.
func newTarget(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	id, err := st.CreateTarget(context.Background(), target.Target{
		Name:              name,
		Host:              "localhost",
		Port:              5432,
		DBName:            "demo",
		Username:          "demo",
		SSLMode:           "disable",
		ScrapeIntervalSec: 15,
		Enabled:           true,
	}, "enc")
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	return id
}

func TestUpsertTargetStatusInsertsThenUpdates(t *testing.T) {
	ctx := context.Background()
	st := newMigratedStore(t)
	id := newTarget(t, st, "alpha")

	success := time.Now().UTC().Truncate(time.Second)
	if err := st.UpsertTargetStatus(ctx, store.TargetStatus{
		TargetID:         id,
		Status:           "up",
		LastSuccessAt:    &success,
		LastAttemptAt:    success,
		ServerVersionNum: 160004,
	}); err != nil {
		t.Fatalf("first upsert: %v", err)
	}

	// Same target again: this must update in place, not violate the primary key.
	if err := st.UpsertTargetStatus(ctx, store.TargetStatus{
		TargetID:            id,
		Status:              "down",
		ConsecutiveFailures: 4,
		LastError:           "dial tcp: connection refused",
		LastSuccessAt:       &success,
		LastAttemptAt:       time.Now().UTC(),
		ServerVersionNum:    160004,
	}); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	all, err := st.ListTargetStatus(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	got, ok := all[id]
	if !ok {
		t.Fatalf("target %d missing from %v", id, all)
	}
	if got.Status != "down" {
		t.Errorf("status = %q, want down", got.Status)
	}
	if got.ConsecutiveFailures != 4 {
		t.Errorf("consecutive_failures = %d, want 4", got.ConsecutiveFailures)
	}
	if got.LastError != "dial tcp: connection refused" {
		t.Errorf("last_error = %q", got.LastError)
	}
	if got.LastSuccessAt == nil || !got.LastSuccessAt.Equal(success) {
		t.Errorf("last_success_at = %v, want %v", got.LastSuccessAt, success)
	}
}

func TestDeletingATargetDeletesItsStatus(t *testing.T) {
	ctx := context.Background()
	st := newMigratedStore(t)
	id := newTarget(t, st, "beta")

	now := time.Now().UTC()
	if err := st.UpsertTargetStatus(ctx, store.TargetStatus{
		TargetID: id, Status: "up", LastAttemptAt: now,
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := st.DeleteTarget(ctx, id); err != nil {
		t.Fatalf("delete target: %v", err)
	}

	all, err := st.ListTargetStatus(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if _, ok := all[id]; ok {
		t.Fatal("status row outlived its target; the cascade is missing")
	}
}
