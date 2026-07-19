package pgstat

import (
	"sort"
	"strings"
	"testing"
)

func TestAtLeast(t *testing.T) {
	tests := []struct {
		name             string
		serverVersionNum int
		major            int
		want             bool
	}{
		{"pg17.0 vs 17", 170000, 17, true},
		{"pg17.4 vs 17", 170004, 17, true},
		{"pg16.3 vs 17", 160003, 17, false},
		{"pg16.0 vs 16", 160000, 16, true},
		{"pg15.5 vs 16", 150005, 16, false},
		{"pg13.0 vs 13", 130000, 13, true},
		{"pg12.9 vs 13", 120009, 13, false},
		{"exactly boundary 170000 vs 18", 170000, 18, false},
		{"pg18.0 vs 17", 180000, 17, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := AtLeast(tt.serverVersionNum, tt.major); got != tt.want {
				t.Errorf("AtLeast(%d, %d) = %v, want %v", tt.serverVersionNum, tt.major, got, tt.want)
			}
		})
	}
}

func TestCheckpointerSQL(t *testing.T) {
	tests := []struct {
		name             string
		serverVersionNum int
		wantView         string
		notWantView      string
	}{
		{"pg17 uses pg_stat_checkpointer", 170000, "pg_stat_checkpointer", "pg_stat_bgwriter"},
		{"pg17.4 uses pg_stat_checkpointer", 170004, "pg_stat_checkpointer", "pg_stat_bgwriter"},
		{"pg16 uses pg_stat_bgwriter", 160000, "pg_stat_bgwriter", "pg_stat_checkpointer"},
		{"pg13 uses pg_stat_bgwriter", 130000, "pg_stat_bgwriter", "pg_stat_checkpointer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CheckpointerSQL(tt.serverVersionNum)
			if !strings.Contains(got, tt.wantView) {
				t.Errorf("CheckpointerSQL(%d) does not reference %q:\n%s", tt.serverVersionNum, tt.wantView, got)
			}
			if strings.Contains(got, tt.notWantView) {
				t.Errorf("CheckpointerSQL(%d) unexpectedly references %q:\n%s", tt.serverVersionNum, tt.notWantView, got)
			}
		})
	}

	// The two version branches must actually differ.
	if CheckpointerSQL(160000) == CheckpointerSQL(170000) {
		t.Errorf("CheckpointerSQL should return different SQL for 160000 and 170000")
	}
}

// childPIDs returns the sorted PIDs directly waiting on n.
func childPIDs(n *BlockNode) []int {
	var out []int
	for _, w := range n.WaitedBy {
		out = append(out, w.PID)
	}
	sort.Ints(out)
	return out
}

// rootPIDs returns the sorted root PIDs of a forest.
func rootPIDs(roots []*BlockNode) []int {
	var out []int
	for _, r := range roots {
		out = append(out, r.PID)
	}
	sort.Ints(out)
	return out
}

func TestBuildBlockingTree_NoEdges(t *testing.T) {
	roots := BuildBlockingTree(nil, nil)
	if len(roots) != 0 {
		t.Fatalf("expected no roots for empty input, got %d", len(roots))
	}
	roots = BuildBlockingTree([]BlockEdge{}, map[int]string{})
	if len(roots) != 0 {
		t.Fatalf("expected no roots for empty slice, got %d", len(roots))
	}
}

func TestBuildBlockingTree_SingleBlockerSingleWaiter(t *testing.T) {
	edges := []BlockEdge{{BlockedPID: 200, BlockingPID: 100}}
	queries := map[int]string{100: "UPDATE t SET x=1", 200: "SELECT * FROM t FOR UPDATE"}

	roots := BuildBlockingTree(edges, queries)
	if got := rootPIDs(roots); len(got) != 1 || got[0] != 100 {
		t.Fatalf("expected single root [100], got %v", got)
	}
	root := roots[0]
	if root.Query != "UPDATE t SET x=1" {
		t.Errorf("root query = %q, want blocker query", root.Query)
	}
	if got := childPIDs(root); len(got) != 1 || got[0] != 200 {
		t.Fatalf("expected waiter [200], got %v", got)
	}
	if root.WaitedBy[0].Query != "SELECT * FROM t FOR UPDATE" {
		t.Errorf("waiter query = %q, want waiter query", root.WaitedBy[0].Query)
	}
}

func TestBuildBlockingTree_OneBlockerMultipleWaiters(t *testing.T) {
	edges := []BlockEdge{
		{BlockedPID: 200, BlockingPID: 100},
		{BlockedPID: 300, BlockingPID: 100},
		{BlockedPID: 400, BlockingPID: 100},
	}
	roots := BuildBlockingTree(edges, nil)
	if got := rootPIDs(roots); len(got) != 1 || got[0] != 100 {
		t.Fatalf("expected single root [100], got %v", got)
	}
	if got := childPIDs(roots[0]); len(got) != 3 || got[0] != 200 || got[1] != 300 || got[2] != 400 {
		t.Fatalf("expected waiters [200 300 400], got %v", got)
	}
	// Blocker with no query text should have empty Query, not panic.
	if roots[0].Query != "" {
		t.Errorf("expected empty query when queries map is nil, got %q", roots[0].Query)
	}
}

func TestBuildBlockingTree_Chain(t *testing.T) {
	// A(100) blocks B(200) blocks C(300).
	edges := []BlockEdge{
		{BlockedPID: 200, BlockingPID: 100},
		{BlockedPID: 300, BlockingPID: 200},
	}
	queries := map[int]string{100: "A", 200: "B", 300: "C"}
	roots := BuildBlockingTree(edges, queries)

	if got := rootPIDs(roots); len(got) != 1 || got[0] != 100 {
		t.Fatalf("expected single root [100], got %v", got)
	}
	a := roots[0]
	if got := childPIDs(a); len(got) != 1 || got[0] != 200 {
		t.Fatalf("expected A's waiter [200], got %v", got)
	}
	b := a.WaitedBy[0]
	if got := childPIDs(b); len(got) != 1 || got[0] != 300 {
		t.Fatalf("expected B's waiter [300], got %v", got)
	}
	c := b.WaitedBy[0]
	if len(c.WaitedBy) != 0 {
		t.Fatalf("expected C to be a leaf, got %d waiters", len(c.WaitedBy))
	}
	if c.Query != "C" {
		t.Errorf("leaf query = %q, want C", c.Query)
	}
}

func TestBuildBlockingTree_SharedBlockerNodeIdentity(t *testing.T) {
	// A backend blocking several waiters must yield exactly one shared node.
	edges := []BlockEdge{
		{BlockedPID: 200, BlockingPID: 100},
		{BlockedPID: 300, BlockingPID: 100},
	}
	roots := BuildBlockingTree(edges, nil)
	if len(roots) != 1 {
		t.Fatalf("expected 1 root, got %d", len(roots))
	}
	if len(roots[0].WaitedBy) != 2 {
		t.Fatalf("expected blocker to hold 2 waiters on one node, got %d", len(roots[0].WaitedBy))
	}
}

func TestBuildBlockingTree_MultipleIndependentRoots(t *testing.T) {
	edges := []BlockEdge{
		{BlockedPID: 200, BlockingPID: 100},
		{BlockedPID: 400, BlockingPID: 300},
	}
	roots := BuildBlockingTree(edges, nil)
	if got := rootPIDs(roots); len(got) != 2 || got[0] != 100 || got[1] != 300 {
		t.Fatalf("expected roots [100 300], got %v", got)
	}
}
