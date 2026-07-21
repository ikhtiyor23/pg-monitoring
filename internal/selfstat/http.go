package selfstat

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

// Middleware records request count, server-error count and latency. It records
// no route dimension, because the registry carries no labels; per-route detail
// belongs in the request log, which already has the path.
func Middleware(reg *Registry) func(http.Handler) http.Handler {
	// Seed both counters so a process that has served requests without erroring
	// reports an error rate of zero rather than a gap in the series.
	reg.Add(APIRequests, 0)
	reg.Add(APIRequestErrors, 0)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)

			reg.Inc(APIRequests)
			reg.Observe(APIRequestDuration, time.Since(start))
			if ww.Status() >= http.StatusInternalServerError {
				reg.Inc(APIRequestErrors)
			}
		})
	}
}
