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

const userKey ctxKey = 0

// User is the authenticated principal for one request.
type User struct {
	ID    int64
	Email string
	Role  Role
}

// UserLookup resolves an email to the caller's current id and role.
// *store.Store satisfies it.
type UserLookup interface {
	LookupUser(ctx context.Context, email string) (id int64, role string, err error)
}

// RequireAuth returns middleware that requires a valid HS256 bearer token and
// an existing account. On success it stores the caller's id, email and current
// role in the request context; on failure it writes a 401 JSON error and does
// not call the next handler.
//
// The role comes from the store on every request rather than from a claim in
// the token. That costs one indexed read per request and buys the property that
// a demotion takes effect immediately: a token minted while its holder was an
// admin does not keep admin rights until it expires.
func RequireAuth(secret []byte, users UserLookup) func(http.Handler) http.Handler {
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

			id, roleStr, err := users.LookupUser(r.Context(), email)
			if err != nil {
				// Either the account was deleted since the token was issued or
				// the store is unreachable. Both leave us unable to establish
				// who is calling, which is a 401.
				httputil.WriteErr(w, http.StatusUnauthorized, "account no longer valid")
				return
			}
			role, ok := ParseRole(roleStr)
			if !ok {
				httputil.WriteErr(w, http.StatusUnauthorized, "account has an unrecognised role")
				return
			}

			logging.SetUser(r.Context(), email)
			ctx := context.WithValue(r.Context(), userKey, User{ID: id, Email: email, Role: role})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole returns middleware that rejects callers below min with 403. It
// must be mounted inside a group already wrapped by RequireAuth; a request with
// no principal in its context is denied.
func RequireRole(min Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u, ok := UserFromContext(r.Context())
			if !ok || !u.Role.AtLeast(min) {
				httputil.WriteErr(w, http.StatusForbidden,
					"this action requires the "+string(min)+" role")
				return
			}
			next.ServeHTTP(w, r.WithContext(r.Context()))
		})
	}
}

// UserFromContext returns the principal stored by RequireAuth.
func UserFromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey).(User)
	return u, ok
}

// ContextWithUser returns ctx carrying u as the authenticated principal. It
// exists so handler tests in other packages can exercise their own role checks
// without minting a token and running the middleware, and so the context key
// itself can stay unexported.
func ContextWithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey, u)
}

// EmailFromContext returns the authenticated user's email, or "" if none is
// present. It is what the audit recorder uses to name the actor.
func EmailFromContext(ctx context.Context) string {
	u, _ := UserFromContext(ctx)
	return u.Email
}
