//go:build integration

package store_test

import (
	"context"
	"errors"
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
