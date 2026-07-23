// Package api assembles the HTTP router from the per-domain handler packages.
package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/ikhtiyor23/pg-monitoring/internal/advancedhttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/audithttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/authhttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/crypto"
	"github.com/ikhtiyor23/pg-monitoring/internal/logging"
	"github.com/ikhtiyor23/pg-monitoring/internal/metricshttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/queryhttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/schemahttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/selfstat"
	"github.com/ikhtiyor23/pg-monitoring/internal/sessionhttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
	"github.com/ikhtiyor23/pg-monitoring/internal/targethttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/userhttp"
)

// Deps carries everything the HTTP layer needs.
type Deps struct {
	Store     *store.Store
	Cipher    *crypto.Cipher
	Registry  *target.Registry
	JWTSecret []byte

	// CORSOrigins lists browser origins allowed to call this API. Empty means
	// no CORS middleware at all, which is correct for the shipped deployment
	// where nginx serves the UI and proxies /api from the same origin.
	CORSOrigins []string

	// Logger receives one record per request. Required.
	Logger *slog.Logger

	// Stats records the API's own request counters. Required.
	Stats *selfstat.Registry
}

// NewRouter builds the top-level /api router.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(logging.Middleware(d.Logger))
	r.Use(selfstat.Middleware(d.Stats))
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	// Only relax the same-origin policy when an operator has said which
	// origins to trust. Defaulting to "*" would let any page on the internet
	// drive this API with a token it convinced a browser to attach.
	if len(d.CORSOrigins) > 0 {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   d.CORSOrigins,
			AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
			AllowedHeaders:   []string{"Authorization", "Content-Type"},
			AllowCredentials: false,
		}))
	}

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", healthHandler(d.Store))

		// Public auth routes (login) plus /me (self-guarded).
		r.Route("/auth", func(r chi.Router) {
			authhttp.RegisterAuth(r, d.Store, d.JWTSecret)
		})

		// Everything below requires a valid token.
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireAuth(d.JWTSecret, d.Store))
			r.Route("/targets", func(r chi.Router) {
				// P1: target CRUD + connection test.
				targethttp.RegisterTargets(r, d.Store, d.Cipher, d.Registry)
				// P2: stored metric history + latest.
				metricshttp.RegisterMetrics(r, d.Store)
				// P3: slow queries + EXPLAIN (live against target).
				queryhttp.RegisterQueries(r, d.Store, d.Registry)
				// P4: schema / table / index / bloat explorer (live).
				schemahttp.RegisterSchema(r, d.Store, d.Registry)
				// P5: sessions + locks + cancel/terminate (live).
				sessionhttp.RegisterSessions(r, d.Store, d.Registry)
				// P6: replication, vacuum, wait events, config, health (live).
				advancedhttp.RegisterAdvanced(r, d.Store, d.Registry)
			})
			// Audit trail of state-changing actions. Top level, not per
			// target: entries outlive the targets they describe.
			r.Route("/audit", func(r chi.Router) {
				audithttp.RegisterAudit(r, d.Store)
			})
			// User management. Admin-only as a whole, so the gate lives here
			// rather than being repeated on four routes.
			r.Route("/users", func(r chi.Router) {
				r.Use(auth.RequireRole(auth.RoleAdmin))
				userhttp.RegisterUsers(r, d.Store)
			})
		})
	})

	return r
}

func healthHandler(s *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		status, code := "ok", http.StatusOK
		if err := s.Pool.Ping(req.Context()); err != nil {
			status, code = "degraded", http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": status,
			"time":   time.Now().UTC(),
		})
	}
}
