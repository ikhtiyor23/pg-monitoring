package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// AuditEntry is one recorded action taken against a monitored target. Only
// state-changing actions are recorded; see migrations/0004_audit_log.sql.
type AuditEntry struct {
	ID         int64          `json:"id"`
	At         time.Time      `json:"at"`
	Actor      string         `json:"actor"`
	Action     string         `json:"action"`
	TargetID   *int64         `json:"target_id"`
	TargetName *string        `json:"target_name"`
	Detail     map[string]any `json:"detail"`
	Succeeded  bool           `json:"succeeded"`
	Error      *string        `json:"error"`
}

// Audit action names. Kept as constants so the strings written to the log and
// the strings a reader filters on cannot drift apart.
const (
	AuditSessionCancel    = "session.cancel"
	AuditSessionTerminate = "session.terminate"
	AuditStatementsReset  = "statements.reset"
)

// RecordAudit appends one entry. Detail may be nil.
//
// It takes targetName as well as targetID because the entry has to stay
// readable after the target is renamed or deleted — the point of an audit trail
// is that it survives the thing it describes.
func (s *Store) RecordAudit(ctx context.Context, e AuditEntry) error {
	detail := e.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("marshal audit detail: %w", err)
	}

	_, err = s.Pool.Exec(ctx, `
		INSERT INTO audit_log (actor, action, target_id, target_name, detail, succeeded, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		e.Actor, e.Action, e.TargetID, e.TargetName, raw, e.Succeeded, e.Error)
	if err != nil {
		return fmt.Errorf("record audit entry: %w", err)
	}
	return nil
}

// ListAudit returns the most recent entries, newest first. A non-nil targetID
// narrows the result to that target. limit is clamped to a sane range so a
// caller cannot ask for the whole table.
//
// Ordering is by id, not by the at timestamp. The identity column is monotonic
// by construction, whereas a wall clock can be stepped backwards by an NTP
// correction or a VM clock adjustment — which was observed in development,
// producing entries that appeared to happen in reverse. at remains the honest
// record of when something happened; id is the honest record of what happened
// first.
func (s *Store) ListAudit(ctx context.Context, targetID *int64, limit int) ([]AuditEntry, error) {
	switch {
	case limit <= 0:
		limit = 100
	case limit > 1000:
		limit = 1000
	}

	rows, err := s.Pool.Query(ctx, `
		SELECT id, at, actor, action, target_id, target_name, detail, succeeded, error
		FROM audit_log
		WHERE $1::bigint IS NULL OR target_id = $1
		ORDER BY id DESC
		LIMIT $2`,
		targetID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var raw []byte
		if err := rows.Scan(
			&e.ID, &e.At, &e.Actor, &e.Action,
			&e.TargetID, &e.TargetName, &raw, &e.Succeeded, &e.Error,
		); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &e.Detail); err != nil {
				return nil, fmt.Errorf("decode audit detail for entry %d: %w", e.ID, err)
			}
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
