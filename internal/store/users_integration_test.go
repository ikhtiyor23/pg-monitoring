//go:build integration

package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/testsupport"
)

// openMigrated returns a store with every migration applied.
func openMigrated(t *testing.T) *store.Store {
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

func TestCreateAndLookupUser(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	id, err := st.CreateUser(ctx, "viewer@example.com", "hash", "viewer")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	gotID, role, err := st.LookupUser(ctx, "viewer@example.com")
	if err != nil {
		t.Fatalf("LookupUser: %v", err)
	}
	if gotID != id || role != "viewer" {
		t.Errorf("LookupUser = (%d, %q), want (%d, %q)", gotID, role, id, "viewer")
	}

	if _, _, err := st.LookupUser(ctx, "nobody@example.com"); !errors.Is(err, store.ErrUserNotFound) {
		t.Errorf("LookupUser for a missing user = %v, want ErrUserNotFound", err)
	}
}

func TestCreateUserRejectsDuplicateEmail(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	if _, err := st.CreateUser(ctx, "dup@example.com", "hash", "viewer"); err != nil {
		t.Fatalf("first CreateUser: %v", err)
	}
	_, err := st.CreateUser(ctx, "dup@example.com", "hash", "admin")
	if !errors.Is(err, store.ErrEmailTaken) {
		t.Errorf("second CreateUser = %v, want ErrEmailTaken", err)
	}
}

func TestUpdateUserKeepsPasswordWhenHashEmpty(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	id, err := st.CreateUser(ctx, "keep@example.com", "original-hash", "viewer")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if err := st.UpdateUser(ctx, id, "operator", ""); err != nil {
		t.Fatalf("UpdateUser: %v", err)
	}

	u, hash, err := st.GetUserByEmail(ctx, "keep@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if u.Role != "operator" {
		t.Errorf("role = %q, want operator", u.Role)
	}
	if hash != "original-hash" {
		t.Errorf("password hash = %q, want it unchanged", hash)
	}

	if err := st.UpdateUser(ctx, id, "operator", "new-hash"); err != nil {
		t.Fatalf("UpdateUser with a new hash: %v", err)
	}
	if _, hash, _ = st.GetUserByEmail(ctx, "keep@example.com"); hash != "new-hash" {
		t.Errorf("password hash = %q, want new-hash", hash)
	}
}

func TestCannotDemoteOrDeleteTheLastAdmin(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	adminID, err := st.CreateUser(ctx, "admin@example.com", "hash", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	otherID, err := st.CreateUser(ctx, "other@example.com", "hash", "viewer")
	if err != nil {
		t.Fatalf("CreateUser viewer: %v", err)
	}

	if err := st.UpdateUser(ctx, adminID, "viewer", ""); !errors.Is(err, store.ErrLastAdmin) {
		t.Errorf("demoting the only admin = %v, want ErrLastAdmin", err)
	}
	if err := st.DeleteUser(ctx, adminID, otherID); !errors.Is(err, store.ErrLastAdmin) {
		t.Errorf("deleting the only admin = %v, want ErrLastAdmin", err)
	}

	// With a second admin in place, both operations are allowed.
	if _, err := st.CreateUser(ctx, "admin2@example.com", "hash", "admin"); err != nil {
		t.Fatalf("CreateUser second admin: %v", err)
	}
	if err := st.UpdateUser(ctx, adminID, "viewer", ""); err != nil {
		t.Errorf("demoting one of two admins: %v", err)
	}
}

func TestCannotDeleteYourself(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	if _, err := st.CreateUser(ctx, "admin@example.com", "hash", "admin"); err != nil {
		t.Fatalf("CreateUser admin: %v", err)
	}
	meID, err := st.CreateUser(ctx, "me@example.com", "hash", "admin")
	if err != nil {
		t.Fatalf("CreateUser me: %v", err)
	}

	if err := st.DeleteUser(ctx, meID, meID); !errors.Is(err, store.ErrSelfDelete) {
		t.Errorf("deleting yourself = %v, want ErrSelfDelete", err)
	}
}

// TestConcurrentDemoteOfDifferentAdminsDoesNotDeadlock exercises the
// invariant lockUserAndAdmins exists to protect: two transactions targeting
// two different admins at the same time must serialise on PostgreSQL's row
// locks, not deadlock. Before the fix, each transaction locked its own target
// row first and only then tried to lock the whole admin set, so Tx1 (waiting
// on B's row) and Tx2 (waiting on A's row) could form a lock cycle that
// PostgreSQL breaks by aborting one side with `deadlock detected` (40P01) —
// an error this package never expected and surfaced to callers as a generic
// failure instead of ErrLastAdmin.
func TestConcurrentDemoteOfDifferentAdminsDoesNotDeadlock(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	adminA, err := st.CreateUser(ctx, "admin-a@example.com", "hash", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin A: %v", err)
	}
	adminB, err := st.CreateUser(ctx, "admin-b@example.com", "hash", "admin")
	if err != nil {
		t.Fatalf("CreateUser admin B: %v", err)
	}

	var (
		wg      sync.WaitGroup
		results [2]error
	)
	start := make(chan struct{})

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		results[0] = st.UpdateUser(ctx, adminA, "viewer", "")
	}()
	go func() {
		defer wg.Done()
		<-start
		results[1] = st.UpdateUser(ctx, adminB, "viewer", "")
	}()
	close(start)
	wg.Wait()

	var (
		nilCount       int
		lastAdminCount int
	)
	for _, err := range results {
		switch {
		case err == nil:
			nilCount++
		case errors.Is(err, store.ErrLastAdmin):
			lastAdminCount++
		default:
			t.Fatalf("unexpected error from concurrent demote (deadlock or other regression): %v", err)
		}
	}
	if nilCount != 1 || lastAdminCount != 1 {
		t.Fatalf("results = %v, want exactly one nil and one ErrLastAdmin", results)
	}

	users, err := st.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	admins := 0
	for _, u := range users {
		if u.Role == "admin" {
			admins++
		}
	}
	if admins != 1 {
		t.Errorf("admins remaining = %d, want 1", admins)
	}
}

func TestListUsersIsOrderedByEmail(t *testing.T) {
	ctx := context.Background()
	st := openMigrated(t)

	for _, e := range []string{"c@example.com", "a@example.com", "b@example.com"} {
		if _, err := st.CreateUser(ctx, e, "hash", "viewer"); err != nil {
			t.Fatalf("CreateUser %s: %v", e, err)
		}
	}
	users, err := st.ListUsers(ctx)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 3 {
		t.Fatalf("len(users) = %d, want 3", len(users))
	}
	if users[0].Email != "a@example.com" || users[2].Email != "c@example.com" {
		t.Errorf("users not ordered by email: %v", users)
	}
}
