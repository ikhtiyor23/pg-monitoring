package pgstat

import "time"

// DatabasesSQL lists non-template databases with their on-disk size. Reads
// pg_database joined with pg_database_size().
const DatabasesSQL = `SELECT
    d.datname,
    pg_database_size(d.datname) AS size_bytes
FROM pg_database d
WHERE NOT d.datistemplate
ORDER BY pg_database_size(d.datname) DESC`

// Database is one row of DatabasesSQL.
type Database struct {
	Datname   string
	SizeBytes int64
}

// TablesSQL returns user tables in the current database with size breakdown and
// activity counters. Reads pg_stat_user_tables joined with the relation's OID so
// pg_total_relation_size() and friends can report byte sizes. toast_bytes is the
// size of the table's TOAST relation (0 when it has none).
const TablesSQL = `SELECT
    t.schemaname,
    t.relname,
    pg_total_relation_size(c.oid)                       AS total_bytes,
    pg_relation_size(c.oid)                             AS table_bytes,
    pg_indexes_size(c.oid)                              AS indexes_bytes,
    COALESCE(pg_total_relation_size(c.reltoastrelid), 0) AS toast_bytes,
    t.n_live_tup,
    t.n_dead_tup,
    t.last_vacuum,
    t.last_autovacuum,
    t.last_analyze,
    t.seq_scan,
    t.idx_scan
FROM pg_stat_user_tables t
JOIN pg_class c ON c.oid = t.relid
ORDER BY pg_total_relation_size(c.oid) DESC`

// Table is one row of TablesSQL. Nullable timestamps/counters use pointers.
type Table struct {
	SchemaName     string
	RelName        string
	TotalBytes     int64
	TableBytes     int64
	IndexesBytes   int64
	ToastBytes     int64
	NLiveTup       int64
	NDeadTup       int64
	LastVacuum     *time.Time
	LastAutovacuum *time.Time
	LastAnalyze    *time.Time
	SeqScan        *int64
	IdxScan        *int64
}

// IndexesSQL returns user indexes with their scan count and size. Reads
// pg_stat_user_indexes joined with pg_relation_size() for on-disk size.
const IndexesSQL = `SELECT
    s.schemaname,
    s.relname,
    s.indexrelname,
    s.idx_scan,
    pg_relation_size(s.indexrelid) AS size_bytes
FROM pg_stat_user_indexes s
ORDER BY pg_relation_size(s.indexrelid) DESC`

// Index is one row of IndexesSQL / UnusedIndexesSQL.
type Index struct {
	SchemaName   string
	RelName      string
	IndexRelName string
	IdxScan      int64
	SizeBytes    int64
}

// UnusedIndexesSQL returns candidate drop targets: indexes that have never been
// scanned and are neither UNIQUE nor backing a PRIMARY KEY / constraint. Reads
// pg_stat_user_indexes joined with pg_index (for indisunique/indisprimary) and
// pg_constraint to exclude constraint-backing indexes.
const UnusedIndexesSQL = `SELECT
    s.schemaname,
    s.relname,
    s.indexrelname,
    s.idx_scan,
    pg_relation_size(s.indexrelid) AS size_bytes
FROM pg_stat_user_indexes s
JOIN pg_index i ON i.indexrelid = s.indexrelid
WHERE s.idx_scan = 0
  AND NOT i.indisunique
  AND NOT i.indisprimary
  AND NOT EXISTS (
        SELECT 1 FROM pg_constraint con
        WHERE con.conindid = s.indexrelid
  )
ORDER BY pg_relation_size(s.indexrelid) DESC`

// DuplicateIndexesSQL finds sets of indexes that are redundant because they
// share the same table, access method, and indexed key columns/expressions.
// Reads pg_index. The grouping key is a normalized signature of the index
// definition; any group with more than one member is reported.
const DuplicateIndexesSQL = `SELECT
    signature,
    count(*)                       AS index_count,
    array_agg(indexrelid::regclass::text ORDER BY indexrelid) AS indexes,
    sum(pg_relation_size(indexrelid))                         AS total_bytes
FROM (
    SELECT
        i.indexrelid,
        i.indrelid || '_' || i.indclass::text || '_' ||
            i.indkey::text || '_' ||
            COALESCE(pg_get_expr(i.indexprs, i.indrelid), '') || '_' ||
            COALESCE(pg_get_expr(i.indpred, i.indrelid), '') AS signature
    FROM pg_index i
    JOIN pg_class c ON c.oid = i.indexrelid
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
) sub
GROUP BY signature
HAVING count(*) > 1
ORDER BY total_bytes DESC`

// DuplicateIndexGroup is one row of DuplicateIndexesSQL. Indexes holds the
// fully-qualified names of the redundant indexes in the group.
type DuplicateIndexGroup struct {
	Signature  string
	IndexCount int64
	Indexes    []string
	TotalBytes int64
}

// TableBloatSQL is a standard statistics-based estimate of table (heap) bloat.
// It reads pg_class / pg_stats / pg_attribute to estimate the expected number of
// pages from average row width and compares it to the actual page count. The
// result is an ESTIMATE (it relies on ANALYZE-maintained statistics), not an
// exact measurement. Adapted from the widely-used check_postgres / pgsql-bloat
// estimation query.
const TableBloatSQL = `SELECT
    schemaname,
    tblname AS relname,
    bs * tblpages AS real_bytes,
    (tblpages - est_tblpages_ff) * bs AS bloat_bytes,
    CASE WHEN tblpages > 0 AND tblpages - est_tblpages_ff > 0
         THEN 100 * (tblpages - est_tblpages_ff) / tblpages::float
         ELSE 0
    END AS bloat_pct
FROM (
    SELECT
        ceil( reltuples / ( (bs - page_hdr) / tpl_size ) ) + ceil( toasttuples / 4 ) AS est_tblpages,
        ceil( reltuples / ( (bs - page_hdr) * fillfactor / (tpl_size * 100) ) ) + ceil( toasttuples / 4 ) AS est_tblpages_ff,
        tblpages, fillfactor, bs, tblid, schemaname, tblname, heappages, toastpages
    FROM (
        SELECT
            ( 4 + tpl_hdr_size + tpl_data_size + (2 * ma)
                - CASE WHEN tpl_hdr_size % ma = 0 THEN ma ELSE tpl_hdr_size % ma END
                - CASE WHEN ceil(tpl_data_size)::int % ma = 0 THEN ma ELSE ceil(tpl_data_size)::int % ma END
            ) AS tpl_size,
            bs - page_hdr AS size_per_block,
            (heappages + toastpages) AS tblpages,
            heappages, toastpages, reltuples, toasttuples, bs, page_hdr,
            tblid, schemaname, tblname, fillfactor, ma
        FROM (
            SELECT
                tbl.oid AS tblid,
                ns.nspname AS schemaname,
                tbl.relname AS tblname,
                tbl.reltuples,
                tbl.relpages AS heappages,
                COALESCE(toast.relpages, 0) AS toastpages,
                COALESCE(toast.reltuples, 0) AS toasttuples,
                COALESCE(substring(array_to_string(tbl.reloptions, ' ')
                    FROM 'fillfactor=([0-9]+)')::smallint, 100) AS fillfactor,
                current_setting('block_size')::numeric AS bs,
                CASE WHEN version() ~ 'mingw32' OR version() ~ '64-bit|x86_64|ppc64|ia64|amd64' THEN 8 ELSE 4 END AS ma,
                24 AS page_hdr,
                23 + CASE WHEN MAX(coalesce(s.null_frac, 0)) > 0 THEN ( 7 + count(s.attname) ) / 8 ELSE 0::int END
                    + CASE WHEN bool_or(att.attname = tbl.relname) THEN 1 ELSE 0 END AS tpl_hdr_size,
                sum( (1 - coalesce(s.null_frac, 0)) * coalesce(s.avg_width, 0) ) AS tpl_data_size
            FROM pg_attribute att
            JOIN pg_class tbl ON att.attrelid = tbl.oid
            JOIN pg_namespace ns ON ns.oid = tbl.relnamespace
            LEFT JOIN pg_stats s ON s.schemaname = ns.nspname
                AND s.tablename = tbl.relname AND s.attname = att.attname
            LEFT JOIN pg_class toast ON tbl.reltoastrelid = toast.oid
            WHERE att.attnum > 0 AND NOT att.attisdropped
              AND tbl.relkind = 'r'
              AND ns.nspname NOT IN ('pg_catalog', 'information_schema')
            GROUP BY 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11
        ) AS s1
    ) AS s2
) AS s3
ORDER BY bloat_bytes DESC`

// TableBloat is one row of TableBloatSQL. All byte/percent values are estimates.
type TableBloat struct {
	SchemaName string
	RelName    string
	RealBytes  int64
	BloatBytes int64
	BloatPct   float64
}
