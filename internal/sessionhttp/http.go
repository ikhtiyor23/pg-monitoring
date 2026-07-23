// Package sessionhttp exposes the session and lock troubleshooting handlers:
// the live backend list, the blocking tree assembled from pg_blocking_pids(),
// and the two destructive actions (cancel a query, terminate a backend).
//
// Everything here runs live against the monitored target through the target
// Registry. The destructive endpoints only succeed when the target role is
// permitted to call pg_cancel_backend / pg_terminate_backend; PostgreSQL
// returns false (rather than an error) when the signal cannot be delivered,
// e.g. because the pid no longer exists, so the response reports the outcome
// instead of assuming success.
//
// The router passed to RegisterSessions is assumed to be already wrapped with
// authentication middleware and mounted under the per-target prefix (e.g.
// /targets) by the caller.
package sessionhttp

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ikhtiyor23/pg-monitoring/internal/audit"
	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgconv"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// RegisterSessions mounts the session handlers onto r using relative routes.
// The caller owns the mount prefix and any auth middleware.
func RegisterSessions(r chi.Router, s *store.Store, reg *target.Registry) {
	h := &handlers{s: s, reg: reg, audit: audit.New(s)}
	r.Get("/{id}/sessions", h.sessions)
	r.Get("/{id}/blocking", h.blocking)

	// Cancelling and terminating change what the monitored database is doing.
	op := r.With(auth.RequireRole(auth.RoleOperator))
	op.Post("/{id}/sessions/{pid}/cancel", h.cancel)
	op.Post("/{id}/sessions/{pid}/terminate", h.terminate)
}

type handlers struct {
	s     *store.Store
	reg   *target.Registry
	audit *audit.Recorder
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

// parsePID reads the {pid} route parameter. PostgreSQL backend pids are
// positive, so anything else is rejected before it reaches the target.
func parsePID(w http.ResponseWriter, r *http.Request) (int32, bool) {
	pid, err := strconv.ParseInt(chi.URLParam(r, "pid"), 10, 32)
	if err != nil || pid <= 0 {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid pid")
		return 0, false
	}
	return int32(pid), true
}

// pool resolves the request's target id to a live pool, writing the error
// response itself when the target is unreachable.
func (h *handlers) pool(w http.ResponseWriter, r *http.Request) (*pgxpool.Pool, bool) {
	id, ok := parseID(w, r)
	if !ok {
		return nil, false
	}
	p, err := h.reg.Get(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "connect to target: "+err.Error())
		return nil, false
	}
	return p, true
}

// sessionRow is one JSON row of the sessions response. Durations are seconds so
// the UI does not have to parse Go duration strings.
type sessionRow struct {
	PID             int        `json:"pid"`
	Datname         *string    `json:"datname"`
	Usename         *string    `json:"usename"`
	ApplicationName string     `json:"application_name"`
	ClientAddr      *string    `json:"client_addr"`
	State           *string    `json:"state"`
	WaitEventType   *string    `json:"wait_event_type"`
	WaitEvent       *string    `json:"wait_event"`
	BackendType     string     `json:"backend_type"`
	XactStart       *time.Time `json:"xact_start"`
	QueryStart      *time.Time `json:"query_start"`
	StateChange     *time.Time `json:"state_change"`
	DurationSeconds *float64   `json:"duration_seconds"`
	Query           string     `json:"query"`
}

func (h *handlers) sessions(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}

	rows, err := pool.Query(r.Context(), pgstat.ActiveSessionsSQL)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	out := []sessionRow{}
	for rows.Next() {
		var s pgstat.ActiveSession
		// duration is an interval; pgx has no direct time.Duration scan for it.
		var duration pgtype.Interval
		if err := rows.Scan(
			&s.PID, &s.Datname, &s.Usename, &s.ApplicationName, &s.ClientAddr,
			&s.State, &s.WaitEventType, &s.WaitEvent, &s.BackendType,
			&s.XactStart, &s.QueryStart, &s.StateChange, &duration, &s.Query,
		); err != nil {
			httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, sessionRow{
			PID:             s.PID,
			Datname:         s.Datname,
			Usename:         s.Usename,
			ApplicationName: s.ApplicationName,
			ClientAddr:      s.ClientAddr,
			State:           s.State,
			WaitEventType:   s.WaitEventType,
			WaitEvent:       s.WaitEvent,
			BackendType:     s.BackendType,
			XactStart:       s.XactStart,
			QueryStart:      s.QueryStart,
			StateChange:     s.StateChange,
			DurationSeconds: pgconv.Seconds(duration),
			Query:           s.Query,
		})
	}
	if err := rows.Err(); err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, out)
}

// blockingEdgeRow is one flat (blocked, blocking) pair, kept alongside the tree
// so the UI can show either a table of waits or the hierarchy.
type blockingEdgeRow struct {
	BlockedPID             int      `json:"blocked_pid"`
	BlockingPID            int      `json:"blocking_pid"`
	BlockedQuery           string   `json:"blocked_query"`
	BlockingQuery          string   `json:"blocking_query"`
	BlockedDurationSeconds *float64 `json:"blocked_duration_seconds"`
}

// blockNodeJSON mirrors pgstat.BlockNode for the wire, renaming WaitedBy to a
// conventional children field.
type blockNodeJSON struct {
	PID      int             `json:"pid"`
	Query    string          `json:"query"`
	WaitedBy []blockNodeJSON `json:"waited_by"`
}

// blockingResponse carries both views of the same lock-wait state.
type blockingResponse struct {
	Edges []blockingEdgeRow `json:"edges"`
	Roots []blockNodeJSON   `json:"roots"`
}

// toJSONNodes converts a BlockNode forest for the wire, always emitting a
// non-nil children slice.
func toJSONNodes(nodes []*pgstat.BlockNode) []blockNodeJSON {
	out := make([]blockNodeJSON, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, blockNodeJSON{
			PID:      n.PID,
			Query:    n.Query,
			WaitedBy: toJSONNodes(n.WaitedBy),
		})
	}
	return out
}

func (h *handlers) blocking(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}

	rows, err := pool.Query(r.Context(), pgstat.BlockingSQL)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	edges := []blockingEdgeRow{}
	treeEdges := []pgstat.BlockEdge{}
	// queries feeds BuildBlockingTree the query text for every pid it will see,
	// from whichever side of the pair the pid appeared on.
	queries := map[int]string{}

	for rows.Next() {
		var b pgstat.BlockingRow
		var blockedDuration pgtype.Interval
		if err := rows.Scan(
			&b.BlockedPID, &b.BlockingPID,
			&b.BlockedQuery, &b.BlockingQuery, &blockedDuration,
		); err != nil {
			httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}

		edges = append(edges, blockingEdgeRow{
			BlockedPID:             b.BlockedPID,
			BlockingPID:            b.BlockingPID,
			BlockedQuery:           b.BlockedQuery,
			BlockingQuery:          b.BlockingQuery,
			BlockedDurationSeconds: pgconv.Seconds(blockedDuration),
		})
		treeEdges = append(treeEdges, pgstat.BlockEdge{
			BlockedPID:  b.BlockedPID,
			BlockingPID: b.BlockingPID,
		})
		queries[b.BlockedPID] = b.BlockedQuery
		queries[b.BlockingPID] = b.BlockingQuery
	}
	if err := rows.Err(); err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, blockingResponse{
		Edges: edges,
		Roots: toJSONNodes(pgstat.BuildBlockingTree(treeEdges, queries)),
	})
}

// signalResult reports whether PostgreSQL delivered the cancel/terminate
// signal. A false Signaled is not an error: it means the backend was already
// gone or the pid was never valid.
type signalResult struct {
	PID      int32 `json:"pid"`
	Signaled bool  `json:"signaled"`
}

func (h *handlers) cancel(w http.ResponseWriter, r *http.Request) {
	h.signal(w, r, pgstat.CancelBackendSQL, store.AuditSessionCancel)
}

func (h *handlers) terminate(w http.ResponseWriter, r *http.Request) {
	h.signal(w, r, pgstat.TerminateBackendSQL, store.AuditSessionTerminate)
}

// signal is the shared body of the two destructive endpoints: resolve the
// target and pid, run the signalling function, record what happened, and
// report what PostgreSQL said.
func (h *handlers) signal(w http.ResponseWriter, r *http.Request, sql, action string) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	pid, ok := parsePID(w, r)
	if !ok {
		return
	}

	pool, err := h.reg.Get(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "connect to target: "+err.Error())
		return
	}

	var signaled bool
	err = pool.QueryRow(r.Context(), sql, pid).Scan(&signaled)

	// Record before responding, and record failures too: an attempt to kill a
	// backend is worth knowing about whether or not it succeeded.
	h.audit.Record(r.Context(), action, id, map[string]any{
		"pid":      pid,
		"signaled": signaled,
	}, err)

	if err != nil {
		// Insufficient privilege on the target is the common failure here, and
		// it is a configuration problem on the target rather than a bad request.
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, signalResult{PID: pid, Signaled: signaled})
}
