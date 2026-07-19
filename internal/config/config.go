// Package config loads runtime configuration from environment variables.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"time"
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

	return c, nil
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
