package pgstat

import "time"

// BlockingSQL returns blocked/blocking backend relationships. Reads
// pg_stat_activity twice, matching each waiting backend to the backends that
// hold the locks it is waiting on via pg_blocking_pids(). One row is produced
// per (blocked, blocking) pair, so a backend blocked by several others appears
// multiple times.
const BlockingSQL = `SELECT
    blocked.pid                         AS blocked_pid,
    blocking.pid                        AS blocking_pid,
    blocked.query                       AS blocked_query,
    blocking.query                      AS blocking_query,
    now() - blocked.query_start         AS blocked_duration
FROM pg_stat_activity AS blocked
JOIN LATERAL unnest(pg_blocking_pids(blocked.pid)) AS bp(pid) ON true
JOIN pg_stat_activity AS blocking ON blocking.pid = bp.pid
WHERE cardinality(pg_blocking_pids(blocked.pid)) > 0
ORDER BY blocked_duration DESC NULLS LAST`

// BlockingRow is one row of BlockingSQL.
type BlockingRow struct {
	BlockedPID      int
	BlockingPID     int
	BlockedQuery    string
	BlockingQuery   string
	BlockedDuration *time.Duration
}

// BlockEdge is a directed lock-wait relationship: BlockedPID is waiting on a
// lock held by BlockingPID.
type BlockEdge struct {
	BlockedPID  int
	BlockingPID int
}

// BlockNode is a node in the blocking tree. WaitedBy holds the backends that are
// (directly) blocked by this PID.
type BlockNode struct {
	PID      int
	Query    string
	WaitedBy []*BlockNode
}

// BuildBlockingTree assembles a forest of blocking relationships from a flat set
// of edges. It returns the root blockers: PIDs that block at least one other
// backend but are not themselves blocked by anyone. Each root carries its
// subtree of waiters (recursively), so chains (A blocks B blocks C) and fan-out
// (one blocker, many waiters) are both represented.
//
// queries maps a PID to its current query text; PIDs absent from the map get an
// empty Query. The function is pure and deterministic: nodes are created in
// first-seen edge order and each PID yields exactly one shared *BlockNode, so a
// backend blocking several waiters is not duplicated.
func BuildBlockingTree(edges []BlockEdge, queries map[int]string) []*BlockNode {
	nodes := make(map[int]*BlockNode)
	// order preserves first-seen insertion order for deterministic output.
	var order []int

	get := func(pid int) *BlockNode {
		n, ok := nodes[pid]
		if !ok {
			n = &BlockNode{PID: pid, Query: queries[pid]}
			nodes[pid] = n
			order = append(order, pid)
		}
		return n
	}

	// blocked tracks every PID that appears as a waiter, so it cannot be a root.
	blocked := make(map[int]bool)

	for _, e := range edges {
		blocker := get(e.BlockingPID)
		waiter := get(e.BlockedPID)
		blocker.WaitedBy = append(blocker.WaitedBy, waiter)
		blocked[e.BlockedPID] = true
	}

	var roots []*BlockNode
	for _, pid := range order {
		if !blocked[pid] {
			roots = append(roots, nodes[pid])
		}
	}
	return roots
}
