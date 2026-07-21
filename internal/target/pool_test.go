package target

import (
	"testing"
	"time"
)

func TestMillis(t *testing.T) {
	tests := []struct {
		name string
		in   time.Duration
		want string
	}{
		{"seconds", 15 * time.Second, "15000"},
		{"sub-second", 250 * time.Millisecond, "250"},
		{"zero disables", 0, "0"},
		{"negative disables", -5 * time.Second, "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := millis(tt.in); got != tt.want {
				t.Errorf("millis(%v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestPoolConfigAppliesGuards(t *testing.T) {
	opts := DefaultPoolOptions()
	cfg, err := poolConfig("postgres://u:p@host:5432/db?sslmode=disable", opts)
	if err != nil {
		t.Fatalf("poolConfig: %v", err)
	}

	if cfg.MaxConns != opts.MaxConns {
		t.Errorf("MaxConns = %d, want %d", cfg.MaxConns, opts.MaxConns)
	}
	if cfg.ConnConfig.ConnectTimeout != opts.ConnectTimeout {
		t.Errorf("ConnectTimeout = %v, want %v", cfg.ConnConfig.ConnectTimeout, opts.ConnectTimeout)
	}

	// The timeouts must ride along as startup parameters so PostgreSQL, not
	// this process, is the thing enforcing them.
	want := map[string]string{
		"application_name":                    ApplicationName,
		"statement_timeout":                   "15000",
		"lock_timeout":                        "3000",
		"idle_in_transaction_session_timeout": "15000",
	}
	for k, v := range want {
		if got := cfg.ConnConfig.RuntimeParams[k]; got != v {
			t.Errorf("RuntimeParams[%q] = %q, want %q", k, got, v)
		}
	}
}

func TestPoolConfigRejectsBadDSN(t *testing.T) {
	if _, err := poolConfig("://not a dsn", DefaultPoolOptions()); err == nil {
		t.Error("poolConfig accepted a malformed DSN")
	}
}

func TestDefaultPoolOptionsAreConservative(t *testing.T) {
	opts := DefaultPoolOptions()

	// pgx's own default is max(4, NumCPU); staying at or below 4 is the whole
	// point of overriding it.
	if opts.MaxConns > 4 {
		t.Errorf("MaxConns = %d, want a small cap (<= 4)", opts.MaxConns)
	}
	if opts.MinConns != 0 {
		t.Errorf("MinConns = %d, want 0 so idle targets cost nothing", opts.MinConns)
	}
	// Every guard must actually be armed; a zero here silently disables it.
	if opts.StatementTimeout <= 0 || opts.LockTimeout <= 0 || opts.IdleInTransactionTimeout <= 0 {
		t.Errorf("a timeout guard is disabled by default: %+v", opts)
	}
}
