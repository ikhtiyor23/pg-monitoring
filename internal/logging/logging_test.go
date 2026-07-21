package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewRespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: parseLevel("warn")}))
	log.Info("suppressed")
	if buf.Len() != 0 {
		t.Fatalf("info record was emitted at warn level: %s", buf.String())
	}
	log.Warn("kept")
	if buf.Len() == 0 {
		t.Fatal("warn record was suppressed at warn level")
	}
}

func TestParseLevelDefaultsToInfo(t *testing.T) {
	if got := parseLevel("nonsense"); got != slog.LevelInfo {
		t.Fatalf("parseLevel(nonsense) = %v, want info", got)
	}
	if got := parseLevel("DEBUG"); got != slog.LevelDebug {
		t.Fatalf("parseLevel(DEBUG) = %v, want debug", got)
	}
}

func TestMiddlewareLogsRequestFields(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	// An inner handler that authenticates, the way RequireAuth does.
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetUser(r.Context(), "dba@example.com")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("hi"))
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/targets", nil)
	Middleware(log)(inner).ServeHTTP(rec, req)

	var rec1 map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &rec1); err != nil {
		t.Fatalf("log line is not JSON: %v (%s)", err, buf.String())
	}
	if rec1["method"] != "GET" {
		t.Errorf("method = %v, want GET", rec1["method"])
	}
	if rec1["path"] != "/api/targets" {
		t.Errorf("path = %v, want /api/targets", rec1["path"])
	}
	if rec1["status"] != float64(http.StatusTeapot) {
		t.Errorf("status = %v, want 418", rec1["status"])
	}
	if rec1["user"] != "dba@example.com" {
		t.Errorf("user = %v, want dba@example.com", rec1["user"])
	}
	if _, ok := rec1["dur_ms"]; !ok {
		t.Error("dur_ms missing")
	}
}

func TestMiddlewareOmitsUserWhenUnauthenticated(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	Middleware(log)(inner).ServeHTTP(rec, req)

	var rec1 map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &rec1); err != nil {
		t.Fatalf("log line is not JSON: %v", err)
	}
	if _, ok := rec1["user"]; ok {
		t.Errorf("user attribute present on an unauthenticated request: %v", rec1["user"])
	}
}
