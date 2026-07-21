// Package config loads runtime configuration from environment variables.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ikhtiyor23/pg-monitoring/internal/target"
)

// Config holds all runtime settings for the api and collector binaries.
type Config struct {
	StoreDSN string
	APIAddr  string

	// MasterKey is the 32-byte AES key used to encrypt target credentials.
	MasterKey []byte
	// JWTSecret signs app auth tokens.
	JWTSecret []byte

	AdminEmail    string
	AdminPassword string

	ScrapeMetrics    time.Duration
	ScrapeStatements time.Duration

	// CORSOrigins lists the browser origins allowed to call the API. The
	// default is the same-origin deployment (nginx proxying /api), which needs
	// no cross-origin access at all. Set CORS_ORIGINS to a comma-separated
	// list, or to "*", only when the UI is served from somewhere else.
	CORSOrigins []string

	// TargetPool bounds what monitoring may cost each watched database.
	TargetPool target.PoolOptions

	// LogLevel is debug|info|warn|error. LogFormat is json|text; text exists
	// so the dev stack stays readable by eye.
	LogLevel  string
	LogFormat string

	// SelfMetricsInterval is how often each process writes its own metrics
	// into the store under metrics.SelfTargetID.
	SelfMetricsInterval time.Duration

	// MetricsAddr, when set, starts a second listener serving the process's
	// own metrics in Prometheus text format. Empty means off.
	MetricsAddr string
}

// Load reads configuration from the environment, applying defaults and
// validating required secrets.
func Load() (*Config, error) {
	c := &Config{
		StoreDSN:      env("STORE_DSN", "postgres://pgmon:pgmon@localhost:5432/pgmon?sslmode=disable"),
		APIAddr:       env("API_ADDR", ":8080"),
		AdminEmail:    env("ADMIN_EMAIL", "admin@example.com"),
		AdminPassword: env("ADMIN_PASSWORD", ""),
	}

	key, err := base64.StdEncoding.DecodeString(env("MASTER_KEY", ""))
	if err != nil {
		return nil, fmt.Errorf("MASTER_KEY is not valid base64: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("MASTER_KEY must decode to 32 bytes, got %d", len(key))
	}
	c.MasterKey = key

	secret := env("JWT_SECRET", "")
	if secret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}
	c.JWTSecret = []byte(secret)

	c.ScrapeMetrics = time.Duration(envInt("SCRAPE_INTERVAL_METRICS", 15)) * time.Second
	c.ScrapeStatements = time.Duration(envInt("SCRAPE_INTERVAL_STATEMENTS", 60)) * time.Second

	c.CORSOrigins = splitList(env("CORS_ORIGINS", ""))

	c.LogLevel = env("LOG_LEVEL", "info")
	c.LogFormat = env("LOG_FORMAT", "json")

	c.SelfMetricsInterval = time.Duration(envInt("SELF_METRICS_INTERVAL_SECONDS", 30)) * time.Second
	c.MetricsAddr = env("METRICS_ADDR", "")

	pool := target.DefaultPoolOptions()
	pool.MaxConns = int32(envInt("TARGET_MAX_CONNS", int(pool.MaxConns)))
	pool.StatementTimeout = time.Duration(
		envInt("TARGET_STATEMENT_TIMEOUT_SECONDS", int(pool.StatementTimeout/time.Second))) * time.Second
	pool.LockTimeout = time.Duration(
		envInt("TARGET_LOCK_TIMEOUT_SECONDS", int(pool.LockTimeout/time.Second))) * time.Second
	c.TargetPool = pool

	return c, nil
}

// splitList parses a comma-separated environment value into a trimmed,
// non-empty slice. An unset or blank value yields nil, which callers read as
// "not configured" rather than "configured to nothing".
func splitList(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
