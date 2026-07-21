package selfstat

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareCountsRequests(t *testing.T) {
	r := NewRegistry()
	h := Middleware(r)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/health", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/health", nil))

	snap := r.Snapshot()
	if got := find(t, snap, APIRequests); got != 2 {
		t.Errorf("%s = %v, want 2", APIRequests, got)
	}
	if got := find(t, snap, APIRequestDuration+"_count"); got != 2 {
		t.Errorf("duration count = %v, want 2", got)
	}
	if got := find(t, snap, APIRequestErrors); got != 0 {
		t.Errorf("%s = %v, want 0", APIRequestErrors, got)
	}
}

func TestMiddlewareCountsServerErrorsOnly(t *testing.T) {
	r := NewRegistry()
	status := http.StatusOK
	h := Middleware(r)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))

	status = http.StatusNotFound
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/x", nil))
	status = http.StatusInternalServerError
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/x", nil))

	if got := find(t, r.Snapshot(), APIRequestErrors); got != 1 {
		t.Fatalf("%s = %v, want 1 (4xx is the caller's fault, not the server's)", APIRequestErrors, got)
	}
}
