package selfstat

import (
	"sync"
	"testing"
	"time"
)

func find(t *testing.T, ms []Metric, name string) float64 {
	t.Helper()
	for _, m := range ms {
		if m.Name == name {
			return m.Value
		}
	}
	t.Fatalf("metric %q not in snapshot %v", name, ms)
	return 0
}

func TestCountersAccumulate(t *testing.T) {
	r := NewRegistry()
	r.Inc("pgmon_test_total")
	r.Inc("pgmon_test_total")
	r.Add("pgmon_test_total", 3)

	if got := find(t, r.Snapshot(), "pgmon_test_total"); got != 5 {
		t.Fatalf("counter = %v, want 5", got)
	}
}

func TestGaugesReplace(t *testing.T) {
	r := NewRegistry()
	r.Set("pgmon_test_gauge", 10)
	r.Set("pgmon_test_gauge", 4)

	if got := find(t, r.Snapshot(), "pgmon_test_gauge"); got != 4 {
		t.Fatalf("gauge = %v, want 4", got)
	}
}

func TestObserveExposesCountAndSum(t *testing.T) {
	r := NewRegistry()
	r.Observe("pgmon_test_duration", 20*time.Millisecond)
	r.Observe("pgmon_test_duration", 40*time.Millisecond)

	snap := r.Snapshot()
	if got := find(t, snap, "pgmon_test_duration_count"); got != 2 {
		t.Errorf("count = %v, want 2", got)
	}
	if got := find(t, snap, "pgmon_test_duration_sum_ms"); got != 60 {
		t.Errorf("sum_ms = %v, want 60", got)
	}
}

func TestSnapshotDoesNotReset(t *testing.T) {
	r := NewRegistry()
	r.Observe("pgmon_test_duration", 10*time.Millisecond)
	_ = r.Snapshot()

	snap := r.Snapshot()
	if got := find(t, snap, "pgmon_test_duration_count"); got != 1 {
		t.Fatalf("count after second snapshot = %v, want 1 (snapshot must not reset)", got)
	}
}

func TestSnapshotIsSortedByName(t *testing.T) {
	r := NewRegistry()
	r.Set("pgmon_z", 1)
	r.Set("pgmon_a", 1)
	r.Inc("pgmon_m_total")

	snap := r.Snapshot()
	for i := 1; i < len(snap); i++ {
		if snap[i-1].Name > snap[i].Name {
			t.Fatalf("snapshot not sorted: %q before %q", snap[i-1].Name, snap[i].Name)
		}
	}
}

func TestRuntimeGauges(t *testing.T) {
	r := NewRegistry()
	r.RuntimeGauges()

	snap := r.Snapshot()
	if got := find(t, snap, Goroutines); got < 1 {
		t.Errorf("goroutines = %v, want at least 1", got)
	}
	if got := find(t, snap, HeapBytes); got <= 0 {
		t.Errorf("heap bytes = %v, want positive", got)
	}
}

func TestConcurrentUseIsSafe(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Inc("pgmon_test_total")
			r.Set("pgmon_test_gauge", 1)
			r.Observe("pgmon_test_duration", time.Millisecond)
			_ = r.Snapshot()
		}()
	}
	wg.Wait()

	if got := find(t, r.Snapshot(), "pgmon_test_total"); got != 50 {
		t.Fatalf("counter = %v, want 50", got)
	}
}
