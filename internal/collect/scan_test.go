package collect

import (
	"testing"

	"github.com/ikhtiyor23/pg-monitoring/internal/metrics"
)

func TestConnMetric(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  string
	}{
		{"active", "active", metrics.ConnPrefix + "active"},
		{"idle", "idle", metrics.ConnPrefix + "idle"},
		{"idle in transaction", "idle in transaction", metrics.ConnPrefix + "idle in transaction"},
		{"empty falls back to unknown", "", metrics.ConnPrefix + "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ConnMetric(tt.state); got != tt.want {
				t.Errorf("ConnMetric(%q) = %q, want %q", tt.state, got, tt.want)
			}
		})
	}
}

func TestScrapeIntervalClamp(t *testing.T) {
	tests := []struct {
		sec     int
		wantSec float64
	}{
		{0, 5},
		{1, 5},
		{5, 5},
		{15, 15},
		{60, 60},
	}
	for _, tt := range tests {
		if got := scrapeInterval(tt.sec).Seconds(); got != tt.wantSec {
			t.Errorf("scrapeInterval(%d) = %vs, want %vs", tt.sec, got, tt.wantSec)
		}
	}
}
