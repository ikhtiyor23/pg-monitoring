package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/logging"
)

// ctxKey is an unexported type for context keys defined in this package so they
// never collide with keys from other packages.
type ctxKey int

const emailKey ctxKey = 0

// RequireAuth returns middleware that requires a valid HS256 bearer token. On
// success it stores the token's email in the request context; on failure it
// writes a 401 JSON error and does not call the next handler.
func RequireAuth(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authz := r.Header.Get("Authorization")
			const prefix = "Bearer "
			if len(authz) <= len(prefix) || !strings.EqualFold(authz[:len(prefix)], prefix) {
				httputil.WriteErr(w, http.StatusUnauthorized, "missing or malformed Authorization header")
				return
			}
			email, err := ParseToken(secret, strings.TrimSpace(authz[len(prefix):]))
			if err != nil {
				httputil.WriteErr(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}
			logging.SetUser(r.Context(), email)
			ctx := context.WithValue(r.Context(), emailKey, email)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// EmailFromContext returns the authenticated user's email stored by RequireAuth,
// or "" if none is present.
func EmailFromContext(ctx context.Context) string {
	email, _ := ctx.Value(emailKey).(string)
	return email
}
