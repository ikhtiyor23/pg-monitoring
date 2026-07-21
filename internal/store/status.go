package store

import (
	"context"
	"time"
)

// TargetStatus is the collector's view of one target's reachability. It is
// stored rather than kept in memory so the API can report it without talking
// to the collector, and so it survives a collector restart.
type TargetStatus struct {
	TargetID            int64      `json:"target_id"`
	Status              string     `json:"status"` // up | degraded | down
	ConsecutiveFailures int        `json:"consecutive_failures"`
	LastError           string     `json:"last_error"`
	LastSuccessAt       *time.Time `json:"last_success_at"`
	LastAttemptAt       time.Time  `json:"last_attempt_at"`
	NextAttemptAt       *time.Time `json:"next_attempt_at"`
	ServerVersionNum    int        `json:"server_version_num"`
}

// UpsertTargetStatus writes one target's status, replacing any previous row.
func (s *Store) UpsertTargetStatus(ctx context.Context, st TargetStatus) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO target_status
			(target_id, status, consecutive_failures, last_error,
			 last_success_at, last_attempt_at, next_attempt_at,
			 server_version_num, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
		ON CONFLICT (target_id) DO UPDATE SET
			status               = EXCLUDED.status,
			consecutive_failures = EXCLUDED.consecutive_failures,
			last_error           = EXCLUDED.last_error,
			last_success_at      = EXCLUDED.last_success_at,
			last_attempt_at      = EXCLUDED.last_attempt_at,
			next_attempt_at      = EXCLUDED.next_attempt_at,
			server_version_num   = EXCLUDED.server_version_num,
			updated_at           = now()`,
		st.TargetID, st.Status, st.ConsecutiveFailures, st.LastError,
		st.LastSuccessAt, st.LastAttemptAt, st.NextAttemptAt, st.ServerVersionNum,
	)
	return err
}

// ListTargetStatus returns every stored status keyed by target id. Targets the
// collector has not attempted yet are absent rather than present-and-zero, so
// callers can tell "never scraped" from "scraped and healthy".
func (s *Store) ListTargetStatus(ctx context.Context) (map[int64]TargetStatus, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT target_id, status, consecutive_failures, last_error,
		       last_success_at, last_attempt_at, next_attempt_at, server_version_num
		FROM target_status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[int64]TargetStatus)
	for rows.Next() {
		var st TargetStatus
		if err := rows.Scan(
			&st.TargetID, &st.Status, &st.ConsecutiveFailures, &st.LastError,
			&st.LastSuccessAt, &st.LastAttemptAt, &st.NextAttemptAt, &st.ServerVersionNum,
		); err != nil {
			return nil, err
		}
		out[st.TargetID] = st
	}
	return out, rows.Err()
}
