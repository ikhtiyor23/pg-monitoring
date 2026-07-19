// Command collector scrapes target PostgreSQL instances on a schedule and
// writes samples into the app's TimescaleDB store.
//
// P0: skeleton that connects to the store and idles. The scraper framework is
// implemented in P2.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ikhtiyor23/pg-monitoring/internal/config"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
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

	log.Printf("collector started (metrics=%s, statements=%s); scraper implemented in P2",
		cfg.ScrapeMetrics, cfg.ScrapeStatements)

	<-ctx.Done()
	log.Println("collector shutting down")
}
