// Package authhttp exposes the HTTP login and identity endpoints, wiring the
// auth package to the store. Routes are registered relative so the caller can
// mount them under a prefix such as /auth.
package authhttp

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// RegisterAuth mounts the auth routes on r: POST /login and GET /me (guarded by
// RequireAuth).
func RegisterAuth(r chi.Router, s *store.Store, secret []byte) {
	r.Post("/login", loginHandler(s, secret))

	r.Group(func(pr chi.Router) {
		pr.Use(auth.RequireAuth(secret))
		pr.Get("/me", meHandler())
	})
}

func loginHandler(s *store.Store, secret []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !httputil.DecodeJSON(w, r, &body) {
			return
		}

		_, hash, err := s.GetUserByEmail(r.Context(), body.Email)
		if err != nil {
			// Same message whether the email is unknown or the password is
			// wrong, so we do not leak which accounts exist.
			httputil.WriteErr(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		if !auth.CheckPassword(hash, body.Password) {
			httputil.WriteErr(w, http.StatusUnauthorized, "invalid credentials")
			return
		}

		token, err := auth.IssueToken(secret, body.Email, 24*time.Hour)
		if err != nil {
			httputil.WriteErr(w, http.StatusInternalServerError, "could not issue token")
			return
		}
		httputil.WriteJSON(w, http.StatusOK, map[string]string{
			"token": token,
			"email": body.Email,
		})
	}
}

func meHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		httputil.WriteJSON(w, http.StatusOK, map[string]string{
			"email": auth.EmailFromContext(r.Context()),
		})
	}
}
