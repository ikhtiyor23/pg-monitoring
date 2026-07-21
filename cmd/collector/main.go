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
	"os"
	"os/signal"
	"syscall"

	"github.com/ikhtiyor23/pg-monitoring/internal/collect"
	"github.com/ikhtiyor23/pg-monitoring/internal/config"
	"github.com/ikhtiyor23/pg-monitoring/internal/crypto"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.StoreDSN)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	defer st.Close()

	cipher, err := crypto.New(cfg.MasterKey)
	if err != nil {
		log.Fatalf("crypto: %v", err)
	}

	registry := target.New(st.GetTarget, cipher.Decrypt, cfg.TargetPool)
	defer registry.CloseAll()

	sc := collect.NewScheduler(st, registry)

	log.Printf("collector started (metrics interval=%s)", cfg.ScrapeMetrics)
	if err := sc.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("scheduler: %v", err)
	}
	log.Println("collector shutting down")
}
