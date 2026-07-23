// Package queryhttp exposes slow-query analysis handlers that run live against
// a monitored target's database (via the target Registry) rather than the app's
// own metric store. It surfaces pg_stat_statements top-N rows, a stats reset,
// and a safety-gated EXPLAIN / EXPLAIN ANALYZE endpoint.
//
// The router passed to RegisterQueries is assumed to be already wrapped with
// authentication middleware and mounted under the per-target prefix (e.g.
// /targets) by the caller.
package queryhttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ikhtiyor23/pg-monitoring/internal/audit"
	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// defaultStatementsLimit is the top-N size used when the client omits ?limit.
const defaultStatementsLimit = 50

// RegisterQueries mounts the slow-query handlers onto r using relative routes.
// The caller owns the mount prefix and any auth middleware.
func RegisterQueries(r chi.Router, s *store.Store, reg *target.Registry) {
	h := &handlers{s: s, reg: reg, audit: audit.New(s)}
	r.Get("/{id}/statements", h.statements)
	// Discarding pg_stat_statements throws away history everyone else is
	// reading, so it is an operator action.
	r.With(auth.RequireRole(auth.RoleOperator)).Post("/{id}/statements/reset", h.reset)
	// EXPLAIN is a viewer action; EXPLAIN ANALYZE executes the statement on the
	// target, so the handler checks the role once it has parsed the body.
	r.Post("/{id}/explain", h.explain)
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

// statementRow is one JSON row of the top-statements response.
type statementRow struct {
	QueryID        *int64  `json:"queryid"`
	Query          string  `json:"query"`
	Calls          int64   `json:"calls"`
	TotalExecMs    float64 `json:"total_exec_ms"`
	MeanExecMs     float64 `json:"mean_exec_ms"`
	Rows           int64   `json:"rows"`
	SharedBlksHit  int64   `json:"shared_blks_hit"`
	SharedBlksRead int64   `json:"shared_blks_read"`
}

// missingExtension reports whether err indicates pg_stat_statements is not
// installed on the target (its view/function does not exist).
func missingExtension(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		// 42P01 undefined_table (the view), 42883 undefined_function (reset()).
		return pgErr.Code == "42P01" || pgErr.Code == "42883"
	}
	return false
}

func (h *handlers) statements(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	limit := defaultStatementsLimit
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}

	pool, err := h.reg.Get(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "connect to target: "+err.Error())
		return
	}

	rows, err := pool.Query(r.Context(), pgstat.TopStatementsSQL, limit)
	if err != nil {
		if missingExtension(err) {
			httputil.WriteErr(w, http.StatusBadRequest,
				"pg_stat_statements not available on target (CREATE EXTENSION pg_stat_statements)")
			return
		}
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	out := []statementRow{}
	for rows.Next() {
		var s pgstat.Statement
		if err := rows.Scan(
			&s.QueryID, &s.Query, &s.Calls, &s.TotalExecTime,
			&s.MeanExecTime, &s.Rows, &s.SharedBlksHit, &s.SharedBlksRead,
		); err != nil {
			httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, statementRow{
			QueryID:        s.QueryID,
			Query:          s.Query,
			Calls:          s.Calls,
			TotalExecMs:    s.TotalExecTime,
			MeanExecMs:     s.MeanExecTime,
			Rows:           s.Rows,
			SharedBlksHit:  s.SharedBlksHit,
			SharedBlksRead: s.SharedBlksRead,
		})
	}
	if err := rows.Err(); err != nil {
		if missingExtension(err) {
			httputil.WriteErr(w, http.StatusBadRequest,
				"pg_stat_statements not available on target (CREATE EXTENSION pg_stat_statements)")
			return
		}
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, out)
}

func (h *handlers) reset(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	pool, err := h.reg.Get(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "connect to target: "+err.Error())
		return
	}

	_, err = pool.Exec(r.Context(), pgstat.StatementsResetSQL)

	// Discarding a target's query statistics destroys history nobody can get
	// back, so it belongs in the audit trail alongside the session signals.
	h.audit.Record(r.Context(), store.AuditStatementsReset, id, nil, err)

	if err != nil {
		if missingExtension(err) {
			httputil.WriteErr(w, http.StatusBadRequest,
				"pg_stat_statements not available on target (CREATE EXTENSION pg_stat_statements)")
			return
		}
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// explainBody is the JSON request payload for the EXPLAIN endpoint.
type explainBody struct {
	Query   string `json:"query"`
	Analyze bool   `json:"analyze"`
}

// allowedExplainPrefixes are the statement kinds permitted through EXPLAIN.
var allowedExplainPrefixes = []string{"select", "with", "insert", "update", "delete"}

// sanitizeExplainQuery validates the user query against the safety rules and
// returns the cleaned single-statement query (no trailing semicolon) on success.
// It rejects anything that is not a single read/write DML statement or that
// smuggles a second statement past a semicolon.
func sanitizeExplainQuery(raw string) (string, bool) {
	q := strings.TrimSpace(raw)
	if q == "" {
		return "", false
	}
	// Permit exactly one optional trailing semicolon; anything else means the
	// body is trying to chain multiple statements.
	core := strings.TrimSpace(strings.TrimSuffix(q, ";"))
	if core == "" || strings.Contains(core, ";") {
		return "", false
	}
	lower := strings.ToLower(core)
	for _, p := range allowedExplainPrefixes {
		// Require the keyword to be a standalone leading word.
		if lower == p || strings.HasPrefix(lower, p+" ") ||
			strings.HasPrefix(lower, p+"\t") || strings.HasPrefix(lower, p+"\n") ||
			strings.HasPrefix(lower, p+"\r") || strings.HasPrefix(lower, p+"(") {
			return core, true
		}
	}
	return "", false
}

func (h *handlers) explain(w http.ResponseWriter, r *http.Request) {
	var body explainBody
	if !httputil.DecodeJSON(w, r, &body) {
		return
	}
	// EXPLAIN ANALYZE executes the statement on the monitored database, so it
	// is an operator action. Plain EXPLAIN only plans, and stays open to
	// viewers. The flag arrives in the body, which is why middleware cannot
	// make this call.
	if body.Analyze {
		u, ok := auth.UserFromContext(r.Context())
		if !ok || !u.Role.AtLeast(auth.RoleOperator) {
			httputil.WriteErr(w, http.StatusForbidden,
				"EXPLAIN ANALYZE executes the statement on the target and requires the operator role")
			return
		}
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	core, ok := sanitizeExplainQuery(body.Query)
	if !ok {
		httputil.WriteErr(w, http.StatusBadRequest,
			"query must be a single SELECT, WITH, INSERT, UPDATE or DELETE statement")
		return
	}

	pool, err := h.reg.Get(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, "connect to target: "+err.Error())
		return
	}

	// Run inside a transaction so we can (a) bound work with a LOCAL statement
	// timeout and (b) ROLLBACK, discarding any side effects of EXPLAIN ANALYZE
	// against a writing statement.
	tx, err := pool.Begin(r.Context())
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Always roll back: EXPLAIN without ANALYZE never executes the plan, and
	// EXPLAIN ANALYZE side effects must be thrown away.
	defer tx.Rollback(r.Context())

	if _, err := tx.Exec(r.Context(), "SET LOCAL statement_timeout = '15s'"); err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	var explainSQL string
	if body.Analyze {
		explainSQL = "EXPLAIN (ANALYZE, FORMAT JSON, BUFFERS) " + core
	} else {
		explainSQL = "EXPLAIN (FORMAT JSON) " + core
	}

	// EXPLAIN (FORMAT JSON) yields exactly one row with one json column.
	var plan []byte
	if err := tx.QueryRow(r.Context(), explainSQL).Scan(&plan); err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "explain failed: "+err.Error())
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]json.RawMessage{
		"plan": json.RawMessage(plan),
	})
}
