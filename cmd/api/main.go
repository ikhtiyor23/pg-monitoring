// Command api serves the pg-monitoring REST/WebSocket API and applies
// database migrations on startup.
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

	"github.com/ikhtiyor23/pg-monitoring/internal/api"
	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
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

	if err := st.Migrate(ctx); err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}
	logger.Info("migrations applied")

	cipher, err := crypto.New(cfg.MasterKey)
	if err != nil {
		logger.Error("cipher", "err", err)
		os.Exit(1)
	}

	// Bootstrap the admin user on first run.
	if err := auth.Bootstrap(ctx, st, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		logger.Error("bootstrap admin", "err", err)
		os.Exit(1)
	}

	// Connection registry for target databases; decrypts creds on demand.
	registry := target.New(st.GetTarget, cipher.Decrypt, cfg.TargetPool)
	defer registry.CloseAll()

	stats := selfstat.NewRegistry()
	flusher := selfstat.NewFlusher(stats, st, cfg.SelfMetricsInterval, "api", logger)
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

	handler := api.NewRouter(api.Deps{
		Store:       st,
		Cipher:      cipher,
		Registry:    registry,
		JWTSecret:   cfg.JWTSecret,
		CORSOrigins: cfg.CORSOrigins,
		Logger:      logger,
		Stats:       stats,
	})

	srv := &http.Server{
		Addr:              cfg.APIAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("api listening", "addr", cfg.APIAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
