package pgstat

import "time"

// currentLSNExpr is the server's current WAL position, valid whether or not the
// server is in recovery.
//
// pg_current_wal_lsn() raises 55000 ("recovery is in progress") on a standby,
// so a cascading standby — one that has its own downstream standbys or slots —
// would fail the replication queries outright. On a standby the meaningful
// reference point is the last position replayed locally, which is what
// downstream servers can have received. This is the comparison PostgreSQL's own
// documentation recommends for lag measurement.
const currentLSNExpr = `CASE WHEN pg_is_in_recovery()
        THEN pg_last_wal_replay_lsn()
        ELSE pg_current_wal_lsn()
   END`

// InRecoverySQL reports whether the server is a standby replaying WAL.
const InRecoverySQL = `SELECT pg_is_in_recovery()`

// ReplicationSQL returns the state of connected downstream servers. Reads
// pg_stat_replication, which is populated on a primary and on a cascading
// standby. lag_bytes is the byte distance between this server's current WAL
// position and the downstream server's replayed LSN. The view is only visible
// to superusers / pg_read_all_stats members.
const ReplicationSQL = `SELECT
    pid,
    usename,
    application_name,
    client_addr::text,
    state,
    sync_state,
    pg_wal_lsn_diff(` + currentLSNExpr + `, replay_lsn) AS lag_bytes,
    write_lag,
    flush_lag,
    replay_lag
FROM pg_stat_replication
ORDER BY pid`

// ReplicationStat is one row of ReplicationSQL. Nullable columns use pointers.
type ReplicationStat struct {
	PID             int
	Usename         *string
	ApplicationName string
	ClientAddr      *string
	State           *string
	SyncState       *string
	LagBytes        *int64
	WriteLag        *time.Duration
	FlushLag        *time.Duration
	ReplayLag       *time.Duration
}

// ReplicationSlotsSQL returns replication slots and the amount of WAL retained
// for each. Reads pg_replication_slots. retained_bytes is the distance between
// the server's current WAL position and the slot's restart_lsn (NULL when
// restart_lsn is unset, e.g. a never-used slot).
const ReplicationSlotsSQL = `SELECT
    slot_name,
    active,
    restart_lsn::text,
    pg_wal_lsn_diff(` + currentLSNExpr + `, restart_lsn) AS retained_bytes
FROM pg_replication_slots
ORDER BY slot_name`

// ReplicationSlot is one row of ReplicationSlotsSQL. Nullable columns use
// pointers; restart_lsn (pg_lsn) is cast to text in the query.
type ReplicationSlot struct {
	SlotName      string
	Active        bool
	RestartLSN    *string
	RetainedBytes *int64
}
