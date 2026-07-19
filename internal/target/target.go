// Package target owns the model, connection registry, and connectivity checks
// for the external PostgreSQL instances that pg-monitoring watches.
//
// It deliberately imports no other internal package: the store and crypto
// dependencies are injected as functions (see Registry) so this package cannot
// participate in an import cycle with the store.
package target

import "time"

// Target describes a monitored PostgreSQL instance. PasswordEnc holds the
// AES-GCM ciphertext of the password and is never serialized to JSON.
type Target struct {
	ID                int64     `json:"id"`
	Name              string    `json:"name"`
	Host              string    `json:"host"`
	Port              int       `json:"port"`
	DBName            string    `json:"dbname"`
	Username          string    `json:"username"`
	SSLMode           string    `json:"sslmode"`
	PasswordEnc       string    `json:"-"`
	ScrapeIntervalSec int       `json:"scrape_interval_sec"`
	Enabled           bool      `json:"enabled"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}
