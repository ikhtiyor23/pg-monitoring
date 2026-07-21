package selfstat

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPromHandlerExposesTextFormat(t *testing.T) {
	r := NewRegistry()
	r.Add(CollectorScrapes, 7)
	r.Set(CollectorTargetsUp, 3)
	r.Observe(CollectorScrapeDuration, 50*time.Millisecond)

	rec := httptest.NewRecorder()
	PromHandler(r).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("content-type = %q, want text/plain...", ct)
	}

	body := rec.Body.String()
	for _, want := range []string{
		"# TYPE pgmon_collector_scrapes_total counter",
		"pgmon_collector_scrapes_total 7",
		"# TYPE pgmon_collector_targets_up gauge",
		"pgmon_collector_targets_up 3",
		"pgmon_collector_scrape_duration_count 1",
		"pgmon_collector_scrape_duration_sum_ms 50",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q\n--- body ---\n%s", want, body)
		}
	}
}

func TestPromHandlerTypesCountSuffixAsCounter(t *testing.T) {
	r := NewRegistry()
	r.Observe(CollectorScrapeDuration, time.Millisecond)

	rec := httptest.NewRecorder()
	PromHandler(r).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	body := rec.Body.String()
	if !strings.Contains(body, "# TYPE pgmon_collector_scrape_duration_count counter") {
		t.Errorf("_count not typed as a counter\n--- body ---\n%s", body)
	}
	if !strings.Contains(body, "# TYPE pgmon_collector_scrape_duration_sum_ms counter") {
		t.Errorf("_sum_ms not typed as a counter\n--- body ---\n%s", body)
	}
}
