// Package logging builds the application's slog logger and the HTTP middleware
// that gives every request exactly one structured log line.
package logging

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// New returns a logger writing to stderr. level is debug|info|warn|error and
// format is json|text; unrecognised values fall back to info and json, because
// a typo in an env var must not stop the process from logging.
func New(level, format string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: parseLevel(level)}
	var h slog.Handler
	if strings.EqualFold(strings.TrimSpace(format), "text") {
		h = slog.NewTextHandler(os.Stderr, opts)
	} else {
		h = slog.NewJSONHandler(os.Stderr, opts)
	}
	return slog.New(h)
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// ctxKey is unexported so keys from this package never collide with another's.
type ctxKey int

const userSlotKey ctxKey = 0

// userSlot is a mutable cell in the request context. The logging middleware
// runs before authentication, so it cannot read a value the auth middleware
// stores in a *derived* context; it can only read one written through a
// pointer it placed in its own.
type userSlot struct{ email string }

// WithUserSlot attaches an empty user slot to ctx.
func WithUserSlot(ctx context.Context) context.Context {
	return context.WithValue(ctx, userSlotKey, &userSlot{})
}

// SetUser records the authenticated user's identity in ctx's slot. It is a
// no-op when no slot is present, so handlers work outside the middleware.
func SetUser(ctx context.Context, email string) {
	if slot, ok := ctx.Value(userSlotKey).(*userSlot); ok {
		slot.email = email
	}
}

// UserFrom returns the identity recorded by SetUser, or "".
func UserFrom(ctx context.Context) string {
	if slot, ok := ctx.Value(userSlotKey).(*userSlot); ok {
		return slot.email
	}
	return ""
}

// Middleware logs one record per request. Mount it after middleware.RequestID
// so request_id is populated. Responses of 500 and above are logged at error
// level; everything else at info.
func Middleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := WithUserSlot(r.Context())
			r = r.WithContext(ctx)

			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)

			attrs := []any{
				"request_id", middleware.GetReqID(ctx),
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"dur_ms", float64(time.Since(start).Microseconds()) / 1000,
			}
			if user := UserFrom(ctx); user != "" {
				attrs = append(attrs, "user", user)
			}

			level := slog.LevelInfo
			if ww.Status() >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			log.Log(ctx, level, "http request", attrs...)
		})
	}
}
