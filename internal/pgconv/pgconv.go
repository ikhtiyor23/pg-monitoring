// Package pgconv holds small pure conversions between pgx wire types and plain
// Go types, for columns pgx cannot scan directly into the shape the pgstat
// result structs use.
package pgconv

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// daysPerMonth is the approximation used when an interval carries a month
// component. PostgreSQL intervals keep months, days and microseconds as
// separate fields precisely because their length is calendar-dependent, so any
// collapse into a fixed time.Duration is lossy. The intervals this package
// converts are elapsed times and replication lags, which never carry months in
// practice; the constant only keeps the conversion total.
const daysPerMonth = 30

// Duration converts a PostgreSQL interval into a *time.Duration, returning nil
// for a SQL NULL. Month components are approximated (see daysPerMonth).
func Duration(iv pgtype.Interval) *time.Duration {
	if !iv.Valid {
		return nil
	}
	d := time.Duration(iv.Microseconds) * time.Microsecond
	d += time.Duration(iv.Days) * 24 * time.Hour
	d += time.Duration(iv.Months) * daysPerMonth * 24 * time.Hour
	return &d
}

// Seconds converts a PostgreSQL interval into a *float64 of seconds, returning
// nil for a SQL NULL. This is the JSON-friendly form used in API responses.
func Seconds(iv pgtype.Interval) *float64 {
	d := Duration(iv)
	if d == nil {
		return nil
	}
	s := d.Seconds()
	return &s
}
