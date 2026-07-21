package pgstat

import "time"

// ReplicationSQL returns the state of connected standbys. Reads
// pg_stat_replication (populated on the primary). lag_bytes is the byte
// distance between the current WAL position and the standby's replayed LSN.
// This view is only visible to superusers / pg_read_all_stats members.
const ReplicationSQL = `SELECT
    pid,
    usename,
    application_name,
    client_addr::text,
    state,
    sync_state,
    pg_wal_lsn_diff(pg_current_wal_lsn(), replay_lsn) AS lag_bytes,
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
// the current WAL position and the slot's restart_lsn (NULL when restart_lsn is
// unset, e.g. a never-used slot).
const ReplicationSlotsSQL = `SELECT
    slot_name,
    active,
    restart_lsn::text,
    pg_wal_lsn_diff(pg_current_wal_lsn(), restart_lsn) AS retained_bytes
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
