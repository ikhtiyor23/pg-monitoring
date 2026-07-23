package auth

import (
	"context"

	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// Bootstrap creates an initial user from email/password when the app_users
// table is empty and both values are non-empty. It is a no-op otherwise.
func Bootstrap(ctx context.Context, s *store.Store, email, password string) error {
	if email == "" || password == "" {
		return nil
	}
	n, err := s.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n != 0 {
		return nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.CreateUser(ctx, email, hash, string(RoleAdmin))
	return err
}
