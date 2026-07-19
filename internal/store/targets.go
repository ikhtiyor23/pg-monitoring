package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// ErrTargetNotFound is returned by GetTarget when no row matches the id.
var ErrTargetNotFound = errors.New("target not found")

const targetColumns = `id, name, host, port, dbname, username, password_enc,
	sslmode, scrape_interval_sec, enabled, created_at, updated_at`

// scanTarget scans one row in targetColumns order into a target.Target.
func scanTarget(row pgx.Row) (target.Target, error) {
	var t target.Target
	err := row.Scan(
		&t.ID,
		&t.Name,
		&t.Host,
		&t.Port,
		&t.DBName,
		&t.Username,
		&t.PasswordEnc,
		&t.SSLMode,
		&t.ScrapeIntervalSec,
		&t.Enabled,
		&t.CreatedAt,
		&t.UpdatedAt,
	)
	return t, err
}

// ListTargets returns all targets ordered by id.
func (s *Store) ListTargets(ctx context.Context) ([]target.Target, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+targetColumns+` FROM targets ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []target.Target
	for rows.Next() {
		t, err := scanTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetTarget returns the target with the given id, or ErrTargetNotFound.
func (s *Store) GetTarget(ctx context.Context, id int64) (target.Target, error) {
	row := s.Pool.QueryRow(ctx,
		`SELECT `+targetColumns+` FROM targets WHERE id = $1`, id)
	t, err := scanTarget(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return target.Target{}, ErrTargetNotFound
	}
	if err != nil {
		return target.Target{}, err
	}
	return t, nil
}

// CreateTarget inserts a new target with the pre-encrypted password and returns
// the generated id.
func (s *Store) CreateTarget(ctx context.Context, t target.Target, passwordEnc string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
		INSERT INTO targets
			(name, host, port, dbname, username, password_enc,
			 sslmode, scrape_interval_sec, enabled)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id`,
		t.Name, t.Host, t.Port, t.DBName, t.Username, passwordEnc,
		t.SSLMode, t.ScrapeIntervalSec, t.Enabled,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateTarget updates the target identified by t.ID. When passwordEnc is empty
// the stored password is preserved; otherwise it is replaced. updated_at is
// bumped to now().
func (s *Store) UpdateTarget(ctx context.Context, t target.Target, passwordEnc string) error {
	query := `
		UPDATE targets SET
			name = $1, host = $2, port = $3, dbname = $4, username = $5,
			sslmode = $6, scrape_interval_sec = $7, enabled = $8,
			updated_at = now()
		WHERE id = $9`
	args := []any{
		t.Name, t.Host, t.Port, t.DBName, t.Username,
		t.SSLMode, t.ScrapeIntervalSec, t.Enabled, t.ID,
	}
	if passwordEnc != "" {
		query = `
			UPDATE targets SET
				name = $1, host = $2, port = $3, dbname = $4, username = $5,
				password_enc = $6, sslmode = $7, scrape_interval_sec = $8,
				enabled = $9, updated_at = now()
			WHERE id = $10`
		args = []any{
			t.Name, t.Host, t.Port, t.DBName, t.Username,
			passwordEnc, t.SSLMode, t.ScrapeIntervalSec, t.Enabled, t.ID,
		}
	}

	tag, err := s.Pool.Exec(ctx, query, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrTargetNotFound
	}
	return nil
}

// DeleteTarget removes the target with the given id.
func (s *Store) DeleteTarget(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM targets WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete target %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTargetNotFound
	}
	return nil
}
