// Package metricshttp exposes read-only HTTP handlers for the collected
// metric time series. It assumes the router passed to RegisterMetrics is
// already wrapped with authentication middleware and mounted under the
// per-target prefix by the caller.
package metricshttp

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ikhtiyor23/pg-monitoring/internal/httputil"
	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
	"github.com/ikhtiyor23/pg-monitoring/internal/store"
)

// defaultStepSeconds is the bucket width used when the client omits ?step.
const defaultStepSeconds = 60

// defaultWindow is how far back ?from defaults to when omitted.
const defaultWindow = time.Hour

// RegisterMetrics mounts the metric read handlers onto r using relative routes.
// The caller owns the mount prefix (e.g. /targets) and any auth middleware.
func RegisterMetrics(r chi.Router, s *store.Store) {
	h := &handlers{s: s}
	r.Get("/{id}/metrics", h.series)
	r.Get("/{id}/latest", h.latest)
}

type handlers struct {
	s *store.Store
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

// parseRange extracts the from/to/step query parameters, applying defaults
// (to=now, from=now-1h, step=60) and validating that any supplied values are
// well formed. Timestamps are RFC3339; step is an integer number of seconds.
func parseRange(q url.Values) (from, to time.Time, step int, err error) {
	now := time.Now().UTC()
	to = now
	from = now.Add(-defaultWindow)
	step = defaultStepSeconds

	if v := q.Get("to"); v != "" {
		to, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, time.Time{}, 0, err
		}
	}
	if v := q.Get("from"); v != "" {
		from, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}, time.Time{}, 0, err
		}
	}
	if v := q.Get("step"); v != "" {
		step, err = strconv.Atoi(v)
		if err != nil {
			return time.Time{}, time.Time{}, 0, err
		}
	}
	return from, to, step, nil
}

func (h *handlers) series(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	metric := q.Get("metric")
	if metric == "" {
		httputil.WriteErr(w, http.StatusBadRequest, "metric is required")
		return
	}
	datname := q.Get("datname")

	from, to, step, err := parseRange(q)
	if err != nil {
		httputil.WriteErr(w, http.StatusBadRequest, "invalid range: "+err.Error())
		return
	}

	points, err := h.s.MetricSeries(r.Context(), id, metric, datname, from, to, step)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if points == nil {
		points = []metrics.Point{}
	}
	httputil.WriteJSON(w, http.StatusOK, points)
}

func (h *handlers) latest(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	samples, err := h.s.LatestSamples(r.Context(), id)
	if err != nil {
		httputil.WriteErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if samples == nil {
		samples = []metrics.Sample{}
	}
	httputil.WriteJSON(w, http.StatusOK, samples)
}
