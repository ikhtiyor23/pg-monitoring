package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Errors returned by the user queries. The handlers map each to a status code,
// so the rules live here — in the transaction that can actually enforce them —
// rather than in a handler that would have to race against a concurrent write.
var (
	// ErrUserNotFound is returned when no row matches.
	ErrUserNotFound = errors.New("user not found")
	// ErrEmailTaken is returned when an insert collides with the unique email.
	ErrEmailTaken = errors.New("email already registered")
	// ErrLastAdmin is returned when an update or delete would leave the
	// installation with no admin, which would lock everyone out of user and
	// target management with no way back in.
	ErrLastAdmin = errors.New("cannot remove the last admin")
	// ErrSelfDelete is returned when a user tries to delete their own account.
	ErrSelfDelete = errors.New("cannot delete your own account")
)

// User is an application user as exposed by the API. The password hash is
// never part of this struct, so it cannot be serialised into a response by
// accident.
type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

// CountUsers returns the number of rows in app_users.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM app_users`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// LookupUser resolves an email to the user's id and current role. It is called
// on every authenticated request, so it is deliberately a single indexed read
// and returns no more than the middleware needs.
func (s *Store) LookupUser(ctx context.Context, email string) (int64, string, error) {
	var (
		id   int64
		role string
	)
	err := s.Pool.QueryRow(ctx,
		`SELECT id, role FROM app_users WHERE email = $1`, email,
	).Scan(&id, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrUserNotFound
	}
	if err != nil {
		return 0, "", err
	}
	return id, role, nil
}

// GetUserByEmail returns the user and their password hash, for login.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, string, error) {
	var (
		u    User
		hash string
	)
	err := s.Pool.QueryRow(ctx,
		`SELECT id, email, role, created_at, password_hash
		 FROM app_users WHERE email = $1`, email,
	).Scan(&u.ID, &u.Email, &u.Role, &u.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrUserNotFound
	}
	if err != nil {
		return User{}, "", err
	}
	return u, hash, nil
}

// ListUsers returns every user ordered by email.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, email, role, created_at FROM app_users ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Email, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// CreateUser inserts a user with the given role and returns its generated id.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash, role string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO app_users (email, password_hash, role)
		 VALUES ($1, $2, $3) RETURNING id`,
		email, passwordHash, role,
	).Scan(&id)
	if isUniqueViolation(err) {
		return 0, ErrEmailTaken
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateUser sets a user's role and, when passwordHash is non-empty, their
// password. It refuses to demote the last admin.
func (s *Store) UpdateUser(ctx context.Context, id int64, role, passwordHash string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	current, admins, err := lockUserAndAdmins(ctx, tx, id)
	if err != nil {
		return err
	}
	if current == "admin" && role != "admin" && admins <= 1 {
		return ErrLastAdmin
	}

	tag, err := tx.Exec(ctx,
		`UPDATE app_users
		 SET role = $2,
		     password_hash = COALESCE(NULLIF($3, ''), password_hash)
		 WHERE id = $1`,
		id, role, passwordHash,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return tx.Commit(ctx)
}

// DeleteUser removes a user. actorID is the id of the caller, who may not
// delete themselves, and the last admin may not be deleted by anyone.
func (s *Store) DeleteUser(ctx context.Context, id, actorID int64) error {
	if id == actorID {
		return ErrSelfDelete
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	current, admins, err := lockUserAndAdmins(ctx, tx, id)
	if err != nil {
		return err
	}
	if current == "admin" && admins <= 1 {
		return ErrLastAdmin
	}

	tag, err := tx.Exec(ctx, `DELETE FROM app_users WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return tx.Commit(ctx)
}

// lockUserAndAdmins locks the target row and every admin row inside tx, then
// reports the target's current role and how many admins exist. Taking the locks
// before counting is what makes "the last admin" a safe check: two concurrent
// demotions serialise instead of both seeing two admins and both succeeding.
//
// All of that locking happens in a single statement, rows ordered by id. A
// second, separate FOR UPDATE statement over an overlapping row set is what
// creates a deadlock: if Tx1 (targeting admin A) and Tx2 (targeting admin B)
// each lock their own target row first and only then try to lock the full
// admin set, Tx1 ends up waiting on B's row (held by Tx2) while Tx2 waits on
// A's row (held by Tx1) — a cycle PostgreSQL can only resolve by aborting one
// side with `deadlock detected` (SQLSTATE 40P01). Locking every row this
// function needs in one ordered statement makes that cycle impossible: both
// transactions request the same rows in the same order, so one simply waits
// for the other instead of each holding what the other wants.
func lockUserAndAdmins(ctx context.Context, tx pgx.Tx, id int64) (role string, admins int, err error) {
	rows, err := tx.Query(ctx, `
		SELECT id, role FROM app_users
		WHERE id = $1 OR role = 'admin'
		ORDER BY id
		FOR UPDATE`, id)
	if err != nil {
		return "", 0, err
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		var (
			rowID   int64
			rowRole string
		)
		if err := rows.Scan(&rowID, &rowRole); err != nil {
			return "", 0, err
		}
		if rowID == id {
			found = true
			role = rowRole
		}
		if rowRole == "admin" {
			admins++
		}
	}
	if err := rows.Err(); err != nil {
		return "", 0, err
	}
	if !found {
		return "", 0, ErrUserNotFound
	}
	return role, admins, nil
}

// isUniqueViolation reports whether err is PostgreSQL's 23505.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
