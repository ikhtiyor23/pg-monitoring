package collect

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/selfstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

const (
	// reconcileInterval is how often the scheduler re-reads the target list to
	// start/stop per-target workers.
	reconcileInterval = 15 * time.Second
	// minScrapeInterval clamps a target's scrape_interval_sec so a misconfigured
	// target cannot hammer itself (or the store).
	minScrapeInterval = 5 * time.Second
)

// Scheduler runs one scrape worker per enabled target, reconciling the set of
// workers against the current target list on a fixed interval.
type Scheduler struct {
	store *store.Store
	reg   *target.Registry
	log   *slog.Logger
	stats *selfstat.Registry

	mu      sync.Mutex
	workers map[int64]context.CancelFunc
}

// NewScheduler returns a Scheduler backed by the given store and connection
// registry, logging through log and recording its own health into stats.
func NewScheduler(s *store.Store, reg *target.Registry, log *slog.Logger, stats *selfstat.Registry) *Scheduler {
	return &Scheduler{
		store:   s,
		reg:     reg,
		log:     log,
		stats:   stats,
		workers: make(map[int64]context.CancelFunc),
	}
}

// Run reconciles workers immediately, then every reconcileInterval, until ctx is
// cancelled. On cancellation it stops every worker and returns ctx.Err().
func (sc *Scheduler) Run(ctx context.Context) error {
	ticker := time.NewTicker(reconcileInterval)
	defer ticker.Stop()

	sc.reconcile(ctx)
	for {
		select {
		case <-ctx.Done():
			sc.stopAll()
			return ctx.Err()
		case <-ticker.C:
			sc.reconcile(ctx)
		}
	}
}

// reconcile starts workers for enabled targets that lack one and stops workers
// whose target was removed or disabled.
func (sc *Scheduler) reconcile(ctx context.Context) {
	targets, err := sc.store.ListTargets(ctx)
	if err != nil {
		// Transient store errors must not kill the loop; try again next tick.
		if ctx.Err() == nil {
			sc.log.Error("list targets", "err", err)
		}
		return
	}

	wanted := make(map[int64]int, len(targets))
	for _, t := range targets {
		if t.Enabled {
			wanted[t.ID] = t.ScrapeIntervalSec
		}
	}

	sc.mu.Lock()
	defer sc.mu.Unlock()

	// Stop workers no longer wanted.
	for id, cancel := range sc.workers {
		if _, ok := wanted[id]; !ok {
			cancel()
			delete(sc.workers, id)
			sc.log.Info("worker stopped", "target_id", id)
		}
	}

	// Start workers newly wanted.
	for id, intervalSec := range wanted {
		if _, ok := sc.workers[id]; ok {
			continue
		}
		wctx, cancel := context.WithCancel(ctx)
		sc.workers[id] = cancel
		interval := scrapeInterval(intervalSec)
		go sc.runWorker(wctx, id, interval)
		sc.log.Info("worker started", "target_id", id, "interval", interval.String())
	}

	sc.stats.Set(selfstat.CollectorTargetsUp, float64(len(sc.workers)))
}

// stopAll cancels every running worker.
func (sc *Scheduler) stopAll() {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	for id, cancel := range sc.workers {
		cancel()
		delete(sc.workers, id)
	}
}

// runWorker scrapes a single target until ctx is cancelled. Every per-tick
// error is recorded and swallowed so an unreachable target never stops the
// worker or the process; consecutive failures lengthen the delay so a target
// that is down does not get hammered at full rate.
func (sc *Scheduler) runWorker(ctx context.Context, id int64, interval time.Duration) {
	var (
		versionNum   int
		haveVer      bool
		sinceVerScan int
		failures     int
		lastSuccess  time.Time
		lastErr      string
	)

	// scrapeOnce returns the error to record, or nil on success.
	scrapeOnce := func() error {
		start := time.Now()
		sc.stats.Inc(selfstat.CollectorScrapes)
		defer func() { sc.stats.Observe(selfstat.CollectorScrapeDuration, time.Since(start)) }()

		pool, err := sc.reg.Get(ctx, id)
		if err != nil {
			// A new pool means a possibly different server, so the cached
			// version must not survive the reconnect.
			haveVer = false
			return fmt.Errorf("get pool: %w", err)
		}
		if !haveVer || sinceVerScan >= VersionRefreshEvery {
			v, err := DetectVersion(ctx, pool)
			if err != nil {
				return fmt.Errorf("detect version: %w", err)
			}
			versionNum = v
			haveVer = true
			sinceVerScan = 0
		}

		samples, scrapeErr := ScrapeMetrics(ctx, pool, id, versionNum, time.Now())

		writeStart := time.Now()
		if err := sc.store.InsertSamples(ctx, samples); err != nil {
			return fmt.Errorf("insert samples: %w", err)
		}
		sc.stats.Observe(selfstat.StoreWriteDuration, time.Since(writeStart))
		sc.stats.Add(selfstat.CollectorSamplesWritten, float64(len(samples)))

		// A partial scrape counts as a failure even though its samples were
		// stored: the target is not fully observable and somebody should know.
		if scrapeErr != nil {
			return fmt.Errorf("scrape: %w", scrapeErr)
		}
		sinceVerScan++
		return nil
	}

	for {
		now := time.Now().UTC()
		if err := scrapeOnce(); err != nil {
			failures++
			lastErr = err.Error()
			sc.stats.Inc(selfstat.CollectorScrapeErrors)
			sc.log.Error("scrape failed",
				"target_id", id, "consecutive_failures", failures, "err", err)
		} else {
			failures = 0
			lastErr = ""
			lastSuccess = now
		}

		delay := BackoffDelay(interval, failures, rand.Float64())
		next := time.Now().UTC().Add(delay)

		st := store.TargetStatus{
			TargetID:            id,
			Status:              DeriveStatus(failures, lastSuccess, now),
			ConsecutiveFailures: failures,
			LastError:           lastErr,
			LastAttemptAt:       now,
			NextAttemptAt:       &next,
			ServerVersionNum:    versionNum,
		}
		if !lastSuccess.IsZero() {
			ls := lastSuccess
			st.LastSuccessAt = &ls
		}
		if err := sc.store.UpsertTargetStatus(ctx, st); err != nil && ctx.Err() == nil {
			sc.log.Error("upsert target status", "target_id", id, "err", err)
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// scrapeInterval converts a target's scrape_interval_sec into a duration,
// clamping to minScrapeInterval.
func scrapeInterval(sec int) time.Duration {
	d := time.Duration(sec) * time.Second
	if d < minScrapeInterval {
		return minScrapeInterval
	}
	return d
}
