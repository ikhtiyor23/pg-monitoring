package selfstat

import (
	"context"
	"log/slog"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
)

// Writer is the subset of the store the flusher needs.
type Writer interface {
	InsertSamples(ctx context.Context, samples []metrics.Sample) error
}

// Flusher periodically copies a Registry into the application's own metric
// store, so the tool's health is visible through the same UI, the same API and
// the same retention policy as everything else it monitors.
type Flusher struct {
	reg       *Registry
	w         Writer
	interval  time.Duration
	component string
	log       *slog.Logger
}

// NewFlusher returns a Flusher writing reg into w every interval, tagged with
// the component name ("api" or "collector").
//
// The component is written into the sample's datname column. Under the self
// target there is no database, so datname is free to carry the only dimension
// these metrics need -- and they do need one: both binaries report goroutine
// counts and heap size under identical names, and without a dimension the two
// processes would overwrite each other into a single meaningless sawtooth.
func NewFlusher(reg *Registry, w Writer, interval time.Duration, component string, log *slog.Logger) *Flusher {
	return &Flusher{reg: reg, w: w, interval: interval, component: component, log: log}
}

// Run flushes on a ticker until ctx is cancelled, then returns ctx.Err().
// A failed flush is logged and skipped: losing a self-metric sample must never
// stop the process that is collecting real ones.
func (f *Flusher) Run(ctx context.Context) error {
	ticker := time.NewTicker(f.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case now := <-ticker.C:
			if err := f.Flush(ctx, now.UTC()); err != nil && ctx.Err() == nil {
				f.log.Error("flush self metrics", "err", err)
			}
		}
	}
}

// Flush writes one snapshot stamped with now.
func (f *Flusher) Flush(ctx context.Context, now time.Time) error {
	f.reg.RuntimeGauges()
	snap := f.reg.Snapshot()

	samples := make([]metrics.Sample, 0, len(snap))
	for _, m := range snap {
		samples = append(samples, metrics.Sample{
			Time:     now,
			TargetID: metrics.SelfTargetID,
			Datname:  f.component,
			Metric:   m.Name,
			Value:    m.Value,
		})
	}
	return f.w.InsertSamples(ctx, samples)
}
