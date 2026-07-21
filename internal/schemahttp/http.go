// Package schemahttp exposes the schema explorer handlers: databases, tables,
// indexes (including unused and duplicate candidates) and estimated table
// bloat. Every handler runs live against the monitored target through the
// target Registry rather than reading the app's own metric store, because these
// are structural facts that are cheap to query on demand and not worth storing
// as a time series.
//
// Catalog-scoped queries (tables, indexes, bloat) only see the database the
// target's DSN connects to; the databases handler lists the whole cluster.
//
// The router passed to RegisterSchema is assumed to be already wrapped with
// authentication middleware and mounted under the per-target prefix (e.g.
// /targets) by the caller.
package schemahttp

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/pgstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// RegisterSchema mounts the schema explorer handlers onto r using relative
// routes. The caller owns the mount prefix and any auth middleware.
func RegisterSchema(r chi.Router, s *store.Store, reg *target.Registry) {
	h := &handlers{s: s, reg: reg}
	r.Get("/{id}/databases", h.databases)
	r.Get("/{id}/tables", h.tables)
	r.Get("/{id}/indexes", h.indexes)
	r.Get("/{id}/indexes/unused", h.unusedIndexes)
	r.Get("/{id}/indexes/duplicate", h.duplicateIndexes)
	r.Get("/{id}/bloat/tables", h.tableBloat)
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

// writeList is the shared tail of every handler: run the query, translate a
// failure into a 500, and emit the rows as JSON.
func writeList[T any](w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, sql string, scan func(pgx.Rows) (T, error)) {
	out, err := queryList(r.Context(), pool, sql, scan)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	httputil.WriteJSON(w, http.StatusOK, out)
}

// databaseRow is one JSON row of the databases response.
type databaseRow struct {
	Datname   string `json:"datname"`
	SizeBytes int64  `json:"size_bytes"`
}

func (h *handlers) databases(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.DatabasesSQL, func(rows pgx.Rows) (databaseRow, error) {
		var d pgstat.Database
		if err := rows.Scan(&d.Datname, &d.SizeBytes); err != nil {
			return databaseRow{}, err
		}
		return databaseRow{Datname: d.Datname, SizeBytes: d.SizeBytes}, nil
	})
}

// tableRow is one JSON row of the tables response. Nullable columns stay
// nullable in JSON so the UI can distinguish "never vacuumed" from "vacuumed at
// the zero time".
type tableRow struct {
	Schema         string     `json:"schema"`
	Name           string     `json:"name"`
	TotalBytes     int64      `json:"total_bytes"`
	TableBytes     int64      `json:"table_bytes"`
	IndexesBytes   int64      `json:"indexes_bytes"`
	ToastBytes     int64      `json:"toast_bytes"`
	LiveTuples     int64      `json:"live_tuples"`
	DeadTuples     int64      `json:"dead_tuples"`
	LastVacuum     *time.Time `json:"last_vacuum"`
	LastAutovacuum *time.Time `json:"last_autovacuum"`
	LastAnalyze    *time.Time `json:"last_analyze"`
	SeqScan        *int64     `json:"seq_scan"`
	IdxScan        *int64     `json:"idx_scan"`
}

func (h *handlers) tables(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.TablesSQL, func(rows pgx.Rows) (tableRow, error) {
		var t pgstat.Table
		if err := rows.Scan(
			&t.SchemaName, &t.RelName,
			&t.TotalBytes, &t.TableBytes, &t.IndexesBytes, &t.ToastBytes,
			&t.NLiveTup, &t.NDeadTup,
			&t.LastVacuum, &t.LastAutovacuum, &t.LastAnalyze,
			&t.SeqScan, &t.IdxScan,
		); err != nil {
			return tableRow{}, err
		}
		return tableRow{
			Schema:         t.SchemaName,
			Name:           t.RelName,
			TotalBytes:     t.TotalBytes,
			TableBytes:     t.TableBytes,
			IndexesBytes:   t.IndexesBytes,
			ToastBytes:     t.ToastBytes,
			LiveTuples:     t.NLiveTup,
			DeadTuples:     t.NDeadTup,
			LastVacuum:     t.LastVacuum,
			LastAutovacuum: t.LastAutovacuum,
			LastAnalyze:    t.LastAnalyze,
			SeqScan:        t.SeqScan,
			IdxScan:        t.IdxScan,
		}, nil
	})
}

// indexRow is one JSON row of the index responses (all, unused, and the
// per-index members of a duplicate group share this shape).
type indexRow struct {
	Schema    string `json:"schema"`
	Table     string `json:"table"`
	Name      string `json:"name"`
	IdxScan   int64  `json:"idx_scan"`
	SizeBytes int64  `json:"size_bytes"`
}

// scanIndex consumes one row of IndexesSQL / UnusedIndexesSQL, which share a
// column list.
func scanIndex(rows pgx.Rows) (indexRow, error) {
	var i pgstat.Index
	if err := rows.Scan(&i.SchemaName, &i.RelName, &i.IndexRelName, &i.IdxScan, &i.SizeBytes); err != nil {
		return indexRow{}, err
	}
	return indexRow{
		Schema:    i.SchemaName,
		Table:     i.RelName,
		Name:      i.IndexRelName,
		IdxScan:   i.IdxScan,
		SizeBytes: i.SizeBytes,
	}, nil
}

func (h *handlers) indexes(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.IndexesSQL, scanIndex)
}

func (h *handlers) unusedIndexes(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.UnusedIndexesSQL, scanIndex)
}

// duplicateGroupRow is one JSON row of the duplicate-index response: a set of
// indexes that are redundant with each other.
type duplicateGroupRow struct {
	Indexes    []string `json:"indexes"`
	IndexCount int64    `json:"index_count"`
	TotalBytes int64    `json:"total_bytes"`
}

func (h *handlers) duplicateIndexes(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.DuplicateIndexesSQL, func(rows pgx.Rows) (duplicateGroupRow, error) {
		var g pgstat.DuplicateIndexGroup
		if err := rows.Scan(&g.Signature, &g.IndexCount, &g.Indexes, &g.TotalBytes); err != nil {
			return duplicateGroupRow{}, err
		}
		// The signature is an internal grouping key (catalog OIDs and vectors);
		// it is deliberately not exposed to the UI.
		return duplicateGroupRow{
			Indexes:    g.Indexes,
			IndexCount: g.IndexCount,
			TotalBytes: g.TotalBytes,
		}, nil
	})
}

// bloatRow is one JSON row of the table bloat response. All values are
// statistics-based ESTIMATES; see pgstat.TableBloatSQL.
type bloatRow struct {
	Schema     string  `json:"schema"`
	Name       string  `json:"name"`
	RealBytes  int64   `json:"real_bytes"`
	BloatBytes int64   `json:"bloat_bytes"`
	BloatPct   float64 `json:"bloat_pct"`
}

func (h *handlers) tableBloat(w http.ResponseWriter, r *http.Request) {
	pool, ok := h.pool(w, r)
	if !ok {
		return
	}
	writeList(w, r, pool, pgstat.TableBloatSQL, func(rows pgx.Rows) (bloatRow, error) {
		var b pgstat.TableBloat
		if err := rows.Scan(&b.SchemaName, &b.RelName, &b.RealBytes, &b.BloatBytes, &b.BloatPct); err != nil {
			return bloatRow{}, err
		}
		return bloatRow{
			Schema:     b.SchemaName,
			Name:       b.RelName,
			RealBytes:  b.RealBytes,
			BloatBytes: b.BloatBytes,
			BloatPct:   b.BloatPct,
		}, nil
	})
}
