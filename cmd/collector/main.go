// Command collector scrapes target PostgreSQL instances on a schedule and
// writes samples into the app's TimescaleDB store.
//
// It reads the target list and per-target credentials from the store, opens a
// pooled connection to each enabled target, scrapes the version-aware metric
// catalog, and bulk-inserts the results. Schema migrations are owned by the api
// binary and are NOT run here.
package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/collect"
	"github.com/ikhtiyor23/pg-monitoring/internal/config"
	"github.com/ikhtiyor23/pg-monitoring/internal/crypto"
	"github.com/ikhtiyor23/pg-monitoring/internal/logging"
	"github.com/ikhtiyor23/pg-monitoring/internal/selfstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		// No configured logger exists yet, so this one failure reports through
		// the standard logger.
		log.Fatalf("config: %v", err)
	}

	logger := logging.New(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.StoreDSN)
	if err != nil {
		logger.Error("open store", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	cipher, err := crypto.New(cfg.MasterKey)
	if err != nil {
		logger.Error("crypto", "err", err)
		os.Exit(1)
	}

	registry := target.New(st.GetTarget, cipher.Decrypt, cfg.TargetPool)
	defer registry.CloseAll()

	stats := selfstat.NewRegistry()
	flusher := selfstat.NewFlusher(stats, st, cfg.SelfMetricsInterval, "collector", logger)
	go func() {
		if err := flusher.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			logger.Error("self metrics flusher", "err", err)
		}
	}()

	if cfg.MetricsAddr != "" {
		metricsSrv := &http.Server{
			Addr:              cfg.MetricsAddr,
			Handler:           selfstat.PromHandler(stats),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			logger.Info("metrics listening", "addr", cfg.MetricsAddr)
			if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("metrics server", "err", err)
			}
		}()
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = metricsSrv.Shutdown(shutdownCtx)
		}()
	}

	sc := collect.NewScheduler(st, registry, logger, stats)

	logger.Info("collector started", "metrics_interval", cfg.ScrapeMetrics.String())
	if err := sc.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("scheduler", "err", err)
		os.Exit(1)
	}
	logger.Info("collector shutting down")
}
