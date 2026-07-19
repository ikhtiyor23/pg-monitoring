package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ErrUserNotFound is returned by GetUserByEmail when no matching row exists.
var ErrUserNotFound = errors.New("user not found")

// CountUsers returns the number of rows in app_users.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM app_users`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// CreateUser inserts a new user and returns its generated id.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO app_users (email, password_hash) VALUES ($1, $2) RETURNING id`,
		email, passwordHash,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// GetUserByEmail looks up a user by email, returning its id and password hash.
// It returns ErrUserNotFound when no row matches.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (id int64, hash string, err error) {
	err = s.Pool.QueryRow(ctx,
		`SELECT id, password_hash FROM app_users WHERE email = $1`, email,
	).Scan(&id, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrUserNotFound
	}
	if err != nil {
		return 0, "", err
	}
	return id, hash, nil
}
