// Package authhttp exposes the HTTP login and identity endpoints, wiring the
// auth package to the store. Routes are registered relative so the caller can
// mount them under a prefix such as /auth.
package authhttp

import (
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/auth"
	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/ratelimit"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// Login throttle. Password checking is bcrypt, so an unthrottled login route
// is both a credential brute-force target and a cheap way to saturate every
// CPU the API has. Ten attempts per minute per address is far more than a
// human needs and far less than an attacker wants.
const (
	loginAttemptLimit  = 10
	loginAttemptWindow = time.Minute
)

// RegisterAuth mounts the auth routes on r: POST /login and GET /me (guarded by
// RequireAuth).
func RegisterAuth(r chi.Router, s *store.Store, secret []byte) {
	limiter := ratelimit.New(loginAttemptLimit, loginAttemptWindow)
	r.Post("/login", loginHandler(s, secret, limiter))

	r.Group(func(pr chi.Router) {
		pr.Use(auth.RequireAuth(secret, s))
		pr.Get("/me", meHandler())
	})
}

func loginHandler(s *store.Store, secret []byte, limiter *ratelimit.Limiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := clientKey(r)
		if !limiter.Allow(key) {
			retry := limiter.RetryAfter(key)
			w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
			log.Printf("auth: throttled login attempts from %s", key)
			httputil.WriteErr(w, http.StatusTooManyRequests,
				"too many login attempts; try again shortly")
			return
		}

		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !httputil.DecodeJSON(w, r, &body) {
			return
		}

		u, hash, err := s.GetUserByEmail(r.Context(), body.Email)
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
			"role":  u.Role,
		})
	}
}

// clientKey identifies the caller for throttling purposes: the address without
// the port.
//
// r.RemoteAddr is "host:port", and the port is a fresh ephemeral number on
// every TCP connection — keying on it directly would give each attempt its own
// bucket and throttle nothing at all. chi's RealIP middleware has already
// replaced RemoteAddr with the forwarded address where a trusted proxy set
// one, so this sees the real client behind nginx.
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		// RealIP leaves a bare address (no port) in place; use it as-is.
		return r.RemoteAddr
	}
	return host
}

func meHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFromContext(r.Context())
		httputil.WriteJSON(w, http.StatusOK, map[string]any{
			"id":    u.ID,
			"email": u.Email,
			"role":  string(u.Role),
		})
	}
}
