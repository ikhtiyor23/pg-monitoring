package selfstat

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
)

type fakeWriter struct {
	batches [][]metrics.Sample
	err     error
}

func (f *fakeWriter) InsertSamples(_ context.Context, s []metrics.Sample) error {
	if f.err != nil {
		return f.err
	}
	f.batches = append(f.batches, s)
	return nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestFlushWritesUnderTheSelfTargetID(t *testing.T) {
	r := NewRegistry()
	r.Inc(CollectorScrapes)

	w := &fakeWriter{}
	f := NewFlusher(r, w, time.Minute, "collector", discardLogger())

	now := time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC)
	if err := f.Flush(context.Background(), now); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if len(w.batches) != 1 {
		t.Fatalf("batches = %d, want 1", len(w.batches))
	}

	var found bool
	for _, s := range w.batches[0] {
		if s.TargetID != metrics.SelfTargetID {
			t.Errorf("sample %q has target_id %d, want %d", s.Metric, s.TargetID, metrics.SelfTargetID)
		}
		// datname carries the component so the api and collector processes,
		// which report identically named runtime gauges, stay separate series.
		if s.Datname != "collector" {
			t.Errorf("sample %q has datname %q, want collector", s.Metric, s.Datname)
		}
		if !s.Time.Equal(now) {
			t.Errorf("sample %q has time %v, want %v", s.Metric, s.Time, now)
		}
		if s.Metric == CollectorScrapes && s.Value == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("%s=1 not in batch %v", CollectorScrapes, w.batches[0])
	}
}

func TestFlushIncludesRuntimeGauges(t *testing.T) {
	w := &fakeWriter{}
	f := NewFlusher(NewRegistry(), w, time.Minute, "api", discardLogger())

	if err := f.Flush(context.Background(), time.Now()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	names := map[string]bool{}
	for _, s := range w.batches[0] {
		names[s.Metric] = true
	}
	if !names[Goroutines] || !names[HeapBytes] {
		t.Fatalf("runtime gauges missing from flush: %v", names)
	}
}

func TestFlushPropagatesWriteErrors(t *testing.T) {
	want := errors.New("store down")
	f := NewFlusher(NewRegistry(), &fakeWriter{err: want}, time.Minute, "api", discardLogger())

	if err := f.Flush(context.Background(), time.Now()); !errors.Is(err, want) {
		t.Fatalf("Flush error = %v, want %v", err, want)
	}
}

func TestRunStopsOnContextCancel(t *testing.T) {
	f := NewFlusher(NewRegistry(), &fakeWriter{}, 10*time.Millisecond, "api", discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.Run(ctx) }()

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}
