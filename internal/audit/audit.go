// Package audit records the actions this tool takes against a monitored
// target: cancelling a query, disconnecting a backend, discarding query
// statistics. Read-only views are not recorded.
package audit

import (
	"context"
	"log"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// Recorder writes audit entries, filling in the actor from the request context
// and the target's current name from the store.
type Recorder struct {
	s *store.Store
}

// New returns a Recorder backed by the app's own store.
func New(s *store.Store) *Recorder {
	return &Recorder{s: s}
}

// Record writes one entry describing an action that has already been attempted.
// actionErr is the error the action returned, or nil on success.
//
// Recording happens after the fact because the outcome is the interesting part,
// and it deliberately does not fail the request: the backend has already been
// terminated by this point, so returning an error would only invite the caller
// to retry and terminate something a second time. A failure to record is
// logged instead, and shows up as store trouble on /api/health.
func (r *Recorder) Record(ctx context.Context, action string, targetID int64, detail map[string]any, actionErr error) {
	e := store.AuditEntry{
		Actor:     actorOrUnknown(ctx),
		Action:    action,
		TargetID:  &targetID,
		Detail:    detail,
		Succeeded: actionErr == nil,
	}
	if actionErr != nil {
		msg := actionErr.Error()
		e.Error = &msg
	}
	// Resolve the name so the entry stays readable after a rename or delete.
	// A lookup failure must not lose the entry: the action still happened.
	if t, err := r.s.GetTarget(ctx, targetID); err == nil {
		name := t.Name
		e.TargetName = &name
	}

	if err := r.s.RecordAudit(ctx, e); err != nil {
		log.Printf("audit: failed to record %s on target %d by %s: %v",
			action, targetID, e.Actor, err)
	}
}

// actorOrUnknown returns the authenticated user's email. Every audited route
// sits behind RequireAuth, so an empty value means a wiring mistake; recording
// it as "unknown" keeps the entry rather than dropping it.
func actorOrUnknown(ctx context.Context) string {
	if email := auth.EmailFromContext(ctx); email != "" {
		return email
	}
	return "unknown"
}
