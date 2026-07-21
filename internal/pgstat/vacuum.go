package pgstat

import "time"

// VacuumProgressSQL returns in-flight VACUUM operations. Reads
// pg_stat_progress_vacuum (available since PG9.6). relid is rendered as a
// qualified relation name via ::regclass.
const VacuumProgressSQL = `SELECT
    pid,
    datname,
    relid::regclass::text AS relation,
    phase,
    heap_blks_total,
    heap_blks_scanned,
    heap_blks_vacuumed
FROM pg_stat_progress_vacuum
ORDER BY pid`

// VacuumProgress is one row of VacuumProgressSQL.
type VacuumProgress struct {
	PID              int
	Datname          *string
	Relation         string
	Phase            string
	HeapBlksTotal    int64
	HeapBlksScanned  int64
	HeapBlksVacuumed int64
}

// TableXIDAgeSQL returns the frozen-XID age of every ordinary/materialized-view
// relation in the current database, oldest first. Reads pg_class. A high age
// approaching autovacuum_freeze_max_age indicates wraparound risk.
//
// relkind is the "char" type, which pgx cannot scan into a Go string, so it is
// cast to text here.
const TableXIDAgeSQL = `SELECT
    c.oid::regclass::text AS relation,
    age(c.relfrozenxid)   AS xid_age,
    c.relkind::text
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'm')
  AND n.nspname NOT IN ('pg_catalog', 'information_schema')
ORDER BY age(c.relfrozenxid) DESC`

// TableXIDAge is one row of TableXIDAgeSQL.
type TableXIDAge struct {
	Relation string
	XIDAge   int64
	RelKind  string
}

// TablesNeedingVacuumSQL returns user tables with dead tuples, ordered by the
// most dead tuples first. Reads pg_stat_user_tables. last_autovacuum is NULL
// when the table has never been autovacuumed.
const TablesNeedingVacuumSQL = `SELECT
    schemaname,
    relname,
    n_live_tup,
    n_dead_tup,
    last_autovacuum,
    last_vacuum
FROM pg_stat_user_tables
WHERE n_dead_tup > 0
ORDER BY n_dead_tup DESC`

// TableVacuumNeed is one row of TablesNeedingVacuumSQL.
type TableVacuumNeed struct {
	SchemaName     string
	RelName        string
	NLiveTup       int64
	NDeadTup       int64
	LastAutovacuum *time.Time
	LastVacuum     *time.Time
}
