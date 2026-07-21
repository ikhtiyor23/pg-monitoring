// Package advancedhttp exposes the remaining live troubleshooting views:
// replication state and slots, vacuum progress / backlog / wraparound risk,
// aggregated wait events, the runtime configuration inspector, and the derived
// health score.
//
// Everything here runs live against the monitored target through the target
// Registry. The replication views work on a standby as well as a primary: the
// SQL picks its WAL reference point based on pg_is_in_recovery(), and the
// replication response reports the server's role so the caller knows which it
// is looking at.
//
// The router passed to RegisterAdvanced is assumed to be already wrapped with
// authentication middleware and mounted under the per-target prefix (e.g.
// /targets) by the caller.
package advancedhttp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgconv"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// RegisterAdvanced mounts the advanced handlers onto r using relative routes.
// The caller owns the mount prefix and any auth middleware.
func RegisterAdvanced(r chi.Router, s *store.Store, reg *target.Registry) {
	h := &handlers{s: s, reg: reg}
	r.Get("/{id}/replication", h.replication)
	r.Get("/{id}/replication/slots", h.replicationSlots)
	r.Get("/{id}/vacuum/progress", h.vacuumProgress)
	r.Get("/{id}/vacuum/needed", h.vacuumNeeded)
	r.Get("/{id}/vacuum/xid-age", h.xidAge)
	r.Get("/{id}/wait-events", h.waitEvents)
	r.Get("/{id}/settings", h.settings)
	r.Get("/{id}/health", h.health)
}

type handlers struct {
	s   *store.Store
	reg *target.Registry
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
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

// insufficientPrivilege reports whether err is PostgreSQL refusing the query
// because the target role lacks the rights to read the view. The monitoring
// role needs pg_monitor (or superuser) for several of these; saying so beats a
// bare 500.
func insufficientPrivilege(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501"
}

// writeQueryErr maps a query failure onto a response, singling out the
// permission case so the UI can point at the fix.
func writeQueryErr(w http.ResponseWriter, err error) {
	if insufficientPrivilege(err) {
		httputil.WriteErr(w, http.StatusForbidden,
			"the target role lacks permission for this view (GRANT pg_monitor TO the monitoring role)")
		return
	}
	httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
}

// queryList runs sql on pool and maps every row with scan, which is responsible
// for consuming exactly one row. It always returns a non-nil slice so the JSON
// response is [] rather than null when the target has nothing to report.
func queryList[T any](ctx context.Context, pool *pgxpool.Pool, sql string, scan func(pgx.Rows) (T, error)) ([]T, error) {
	rows, err := pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// writeList is the shared tail of the list handlers: run the query, translate a
// failure into the right status, and emit the rows as JSON.
func writeList[T any](w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, sql string, scan func(pgx.Rows) (T, error)) {
	out, err := queryList(r.Context(), pool, sql, scan)
	if err != nil {
		writeQueryErr(w, err)
		return
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}

// replicationRow is one JSON row of the replication response. Lags are seconds
// so the UI does not have to parse Go duration strings.
type replicationRow struct {
	PID              int      `json:"pid"`
	Usename          *string  `json:"usename"`
	ApplicationName  string   `json:"application_name"`
	ClientAddr       *string  `json:"client_addr"`
	State            *string  `json:"state"`
	SyncState        *string  `json:"sync_state"`
	LagBytes         *int64   `json:"lag_bytes"`
	WriteLagSeconds  *float64 `json:"write_lag_seconds"`
	FlushLagSeconds  *float64 `json:"flush_lag_seconds"`
	ReplayLagSeconds *float64 `json:"replay_lag_seconds"`
}

// replicationResponse reports the server's own role alongside its downstream
// servers. Without in_recovery an empty standby list is ambiguous: it could
// mean a primary with nothing attached, or a standby at the end of the chain.
type replicationResponse struct {
	InRecovery bool             `json:"in_recovery"`
	Standbys   []replicationRow `json:"standbys"`
}

func (h *handlers) replication(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}

	var inRecovery bool
	if err := pool.QueryRow(r.Context(), pgstat.InRecoverySQL).Scan(&inRecovery); err != nil {
		writeQueryErr(w, err)
		return
	}

	standbys, err := queryList(r.Context(), pool, pgstat.ReplicationSQL, func(rows pgx.Rows) (replicationRow, error) {
		var s pgstat.ReplicationStat
		// The three lag columns are intervals; pgx has no direct
		// time.Duration scan for them.
		var writeLag, flushLag, replayLag pgtype.Interval
		if err := rows.Scan(
			&s.PID, &s.Usename, &s.ApplicationName, &s.ClientAddr,
			&s.State, &s.SyncState, &s.LagBytes,
			&writeLag, &flushLag, &replayLag,
		); err != nil {
			return replicationRow{}, err
		}
		return replicationRow{
			PID:              s.PID,
			Usename:          s.Usename,
			ApplicationName:  s.ApplicationName,
			ClientAddr:       s.ClientAddr,
			State:            s.State,
			SyncState:        s.SyncState,
			LagBytes:         s.LagBytes,
			WriteLagSeconds:  pgconv.Seconds(writeLag),
			FlushLagSeconds:  pgconv.Seconds(flushLag),
			ReplayLagSeconds: pgconv.Seconds(replayLag),
		}, nil
	})
	if err != nil {
		writeQueryErr(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, replicationResponse{
		InRecovery: inRecovery,
		Standbys:   standbys,
	})
}

// slotRow is one JSON row of the replication slots response.
type slotRow struct {
	SlotName      string  `json:"slot_name"`
	Active        bool    `json:"active"`
	RestartLSN    *string `json:"restart_lsn"`
	RetainedBytes *int64  `json:"retained_bytes"`
}

func (h *handlers) replicationSlots(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.ReplicationSlotsSQL, func(rows pgx.Rows) (slotRow, error) {
		var s pgstat.ReplicationSlot
		if err := rows.Scan(&s.SlotName, &s.Active, &s.RestartLSN, &s.RetainedBytes); err != nil {
			return slotRow{}, err
		}
		return slotRow{
			SlotName:      s.SlotName,
			Active:        s.Active,
			RestartLSN:    s.RestartLSN,
			RetainedBytes: s.RetainedBytes,
		}, nil
	})
}

// vacuumProgressRow is one JSON row of the in-flight vacuum response.
// ProgressPct is derived here rather than in SQL so a zero block total cannot
// produce a division by zero.
type vacuumProgressRow struct {
	PID              int     `json:"pid"`
	Datname          *string `json:"datname"`
	Relation         string  `json:"relation"`
	Phase            string  `json:"phase"`
	HeapBlksTotal    int64   `json:"heap_blks_total"`
	HeapBlksScanned  int64   `json:"heap_blks_scanned"`
	HeapBlksVacuumed int64   `json:"heap_blks_vacuumed"`
	ProgressPct      float64 `json:"progress_pct"`
}

func (h *handlers) vacuumProgress(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.VacuumProgressSQL, func(rows pgx.Rows) (vacuumProgressRow, error) {
		var v pgstat.VacuumProgress
		if err := rows.Scan(
			&v.PID, &v.Datname, &v.Relation, &v.Phase,
			&v.HeapBlksTotal, &v.HeapBlksScanned, &v.HeapBlksVacuumed,
		); err != nil {
			return vacuumProgressRow{}, err
		}
		var pct float64
		if v.HeapBlksTotal > 0 {
			pct = 100 * float64(v.HeapBlksScanned) / float64(v.HeapBlksTotal)
		}
		return vacuumProgressRow{
			PID:              v.PID,
			Datname:          v.Datname,
			Relation:         v.Relation,
			Phase:            v.Phase,
			HeapBlksTotal:    v.HeapBlksTotal,
			HeapBlksScanned:  v.HeapBlksScanned,
			HeapBlksVacuumed: v.HeapBlksVacuumed,
			ProgressPct:      pct,
		}, nil
	})
}

// vacuumNeedRow is one JSON row of the vacuum backlog response: tables holding
// dead tuples, worst first.
type vacuumNeedRow struct {
	Schema         string     `json:"schema"`
	Name           string     `json:"name"`
	LiveTuples     int64      `json:"live_tuples"`
	DeadTuples     int64      `json:"dead_tuples"`
	DeadPct        float64    `json:"dead_pct"`
	LastAutovacuum *time.Time `json:"last_autovacuum"`
	LastVacuum     *time.Time `json:"last_vacuum"`
}

func (h *handlers) vacuumNeeded(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.TablesNeedingVacuumSQL, func(rows pgx.Rows) (vacuumNeedRow, error) {
		var v pgstat.TableVacuumNeed
		if err := rows.Scan(
			&v.SchemaName, &v.RelName, &v.NLiveTup, &v.NDeadTup,
			&v.LastAutovacuum, &v.LastVacuum,
		); err != nil {
			return vacuumNeedRow{}, err
		}
		// Dead ratio is over live+dead, which is what "how much of this table is
		// garbage" means; a table of only dead tuples reports 100%.
		var pct float64
		if total := v.NLiveTup + v.NDeadTup; total > 0 {
			pct = 100 * float64(v.NDeadTup) / float64(total)
		}
		return vacuumNeedRow{
			Schema:         v.SchemaName,
			Name:           v.RelName,
			LiveTuples:     v.NLiveTup,
			DeadTuples:     v.NDeadTup,
			DeadPct:        pct,
			LastAutovacuum: v.LastAutovacuum,
			LastVacuum:     v.LastVacuum,
		}, nil
	})
}

// xidAgeRow is one JSON row of the wraparound-risk response.
type xidAgeRow struct {
	Relation string `json:"relation"`
	XIDAge   int64  `json:"xid_age"`
	RelKind  string `json:"relkind"`
}

func (h *handlers) xidAge(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.TableXIDAgeSQL, func(rows pgx.Rows) (xidAgeRow, error) {
		var x pgstat.TableXIDAge
		if err := rows.Scan(&x.Relation, &x.XIDAge, &x.RelKind); err != nil {
			return xidAgeRow{}, err
		}
		return xidAgeRow{Relation: x.Relation, XIDAge: x.XIDAge, RelKind: x.RelKind}, nil
	})
}

// waitEventRow is one JSON row of the wait-events response.
type waitEventRow struct {
	Type  string `json:"type"`
	Event string `json:"event"`
	Count int64  `json:"count"`
}

func (h *handlers) waitEvents(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.WaitEventsSQL, func(rows pgx.Rows) (waitEventRow, error) {
		var e pgstat.WaitEvent
		if err := rows.Scan(&e.WaitEventType, &e.WaitEvent, &e.Count); err != nil {
			return waitEventRow{}, err
		}
		return waitEventRow{Type: e.WaitEventType, Event: e.WaitEvent, Count: e.Count}, nil
	})
}

// settingRow is one JSON row of the configuration inspector response.
type settingRow struct {
	Name       string  `json:"name"`
	Setting    string  `json:"setting"`
	Unit       *string `json:"unit"`
	Category   string  `json:"category"`
	Context    string  `json:"context"`
	Source     string  `json:"source"`
	BootVal    *string `json:"boot_val"`
	ShortDesc  string  `json:"short_desc"`
	NonDefault bool    `json:"non_default"`
}

// settings lists pg_settings. With ?non_default=1 it returns only parameters
// that have been changed from their built-in default, which is the short list
// worth reviewing on an unfamiliar server.
func (h *handlers) settings(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}

	onlyNonDefault := r.URL.Query().Get("non_default") == "1"

	out, err := queryList(r.Context(), pool, pgstat.SettingsSQL, func(rows pgx.Rows) (settingRow, error) {
		var s pgstat.Setting
		if err := rows.Scan(
			&s.Name, &s.Setting, &s.Unit, &s.Category, &s.Context,
			&s.Source, &s.BootVal, &s.ShortDesc, &s.NonDefault,
		); err != nil {
			return settingRow{}, err
		}
		return settingRow{
			Name:       s.Name,
			Setting:    s.Setting,
			Unit:       s.Unit,
			Category:   s.Category,
			Context:    s.Context,
			Source:     s.Source,
			BootVal:    s.BootVal,
			ShortDesc:  s.ShortDesc,
			NonDefault: s.NonDefault,
		}, nil
	})
	if err != nil {
		writeQueryErr(w, err)
		return
	}

	if onlyNonDefault {
		filtered := make([]settingRow, 0, len(out))
		for _, s := range out {
			if s.NonDefault {
				filtered = append(filtered, s)
			}
		}
		out = filtered
	}

	httputil.WriteJSON(w, http.StatusOK, out)
}

// health returns the derived health score for the target, computed by
// pgstat.HealthScore from a single cluster-wide snapshot query.
func (h *handlers) health(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}

	var s pgstat.HealthSnapshot
	if err := pool.QueryRow(r.Context(), pgstat.HealthSnapshotSQL).Scan(
		&s.BlksHit, &s.BlksRead, &s.Deadlocks,
		&s.Backends, &s.MaxConnections,
		&s.MaxFrozenXIDAge, &s.AutovacuumFreezeMaxAge,
		&s.BlockedBackends,
	); err != nil {
		writeQueryErr(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, pgstat.HealthScore(s))
}
