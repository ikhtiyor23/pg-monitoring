// Package api assembles the HTTP router from the per-domain handler packages.
package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/authhttp"
	"github.com/ikhtiyor23/pg-monitoring/internal/crypto"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
	"github.com/ikhtiyor23/pg-monitoring/internal/target"
	"github.com/ikhtiyor23/pg-monitoring/internal/targethttp"
)

// Deps carries everything the HTTP layer needs.
type Deps struct {
	Store     *store.Store
	Cipher    *crypto.Cipher
	Registry  *target.Registry
	JWTSecret []byte
}

// NewRouter builds the top-level /api router.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		AllowCredentials: false,
	}))

	r.Route("/api", func(r chi.Router) {
		r.Get("/health", healthHandler(d.Store))

		// Public auth routes (login) plus /me (self-guarded).
		r.Route("/auth", func(r chi.Router) {
			authhttp.RegisterAuth(r, d.Store, d.JWTSecret)
		})

		// Everything below requires a valid token.
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireAuth(d.JWTSecret))
			r.Route("/targets", func(r chi.Router) {
				targethttp.RegisterTargets(r, d.Store, d.Cipher, d.Registry)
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
