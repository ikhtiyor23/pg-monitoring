// Package selfstat is the process's own metric registry. It describes
// pg-monitoring itself -- how long scrapes take, how often they fail, how much
// memory the process holds -- rather than any monitored database.
//
// Values carry no labels. That is deliberate: they are stored in the same
// metric_sample table as target metrics, whose only dimension is a database
// name, and per-target collector health belongs in target_status where it can
// carry an error string and a timestamp.
package selfstat

import (
	"runtime"
	"sort"
	"sync"
	"time"
)

// Metric names. Anything ending in _total is a cumulative counter.
const (
	CollectorScrapes        = "pgmon_collector_scrapes_total"
	CollectorScrapeErrors   = "pgmon_collector_scrape_errors_total"
	CollectorSamplesWritten = "pgmon_collector_samples_written_total"
	CollectorScrapeDuration = "pgmon_collector_scrape_duration"
	CollectorTargetsUp      = "pgmon_collector_targets_up"
	StoreWriteDuration      = "pgmon_store_write_duration"
	APIRequests             = "pgmon_api_requests_total"
	APIRequestErrors        = "pgmon_api_request_errors_total"
	APIRequestDuration      = "pgmon_api_request_duration"
	Goroutines              = "pgmon_goroutines"
	HeapBytes               = "pgmon_heap_bytes"
)

// Metric is one flattened reading from a Registry.
type Metric struct {
	Name  string
	Value float64
}

// timing accumulates a call count and total duration. Both are cumulative:
// a reader derives the mean over an interval from the deltas of the pair.
type timing struct {
	count float64
	sumMS float64
}

// Registry holds process-local counters, gauges and timings. Every method is
// safe for concurrent use.
type Registry struct {
	mu       sync.Mutex
	counters map[string]float64
	gauges   map[string]float64
	timings  map[string]*timing
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{
		counters: make(map[string]float64),
		gauges:   make(map[string]float64),
		timings:  make(map[string]*timing),
	}
}

// Inc adds one to a counter.
func (r *Registry) Inc(name string) { r.Add(name, 1) }

// Add adds v to a counter.
func (r *Registry) Add(name string, v float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counters[name] += v
}

// Set replaces a gauge's value.
func (r *Registry) Set(name string, v float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gauges[name] = v
}

// Observe records one duration under name, exposed on snapshot as
// name_count and name_sum_ms.
func (r *Registry) Observe(name string, d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.timings[name]
	if !ok {
		t = &timing{}
		r.timings[name] = t
	}
	t.count++
	t.sumMS += float64(d.Microseconds()) / 1000
}

// RuntimeGauges records Go runtime facts. Call it immediately before Snapshot.
func (r *Registry) RuntimeGauges() {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	r.Set(Goroutines, float64(runtime.NumGoroutine()))
	r.Set(HeapBytes, float64(ms.HeapAlloc))
}

// Snapshot flattens the registry, sorted by name. It resets nothing, so any
// number of readers can consume it independently.
func (r *Registry) Snapshot() []Metric {
	r.mu.Lock()
	out := make([]Metric, 0, len(r.counters)+len(r.gauges)+2*len(r.timings))
	for name, v := range r.counters {
		out = append(out, Metric{Name: name, Value: v})
	}
	for name, v := range r.gauges {
		out = append(out, Metric{Name: name, Value: v})
	}
	for name, t := range r.timings {
		out = append(out,
			Metric{Name: name + "_count", Value: t.count},
			Metric{Name: name + "_sum_ms", Value: t.sumMS},
		)
	}
	r.mu.Unlock()

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
