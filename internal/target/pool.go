package target

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolOptions bounds what monitoring may cost the servers it watches. A
// monitoring tool is a guest on someone else's production database: it must
// never be the reason that database runs out of connections, holds a lock, or
// keeps a transaction open.
//
// The two timeouts that matter most are enforced by PostgreSQL itself, as
// session-level GUCs sent at connection startup, so they hold even if this
// process hangs or is killed mid-query.
type PoolOptions struct {
	// MaxConns caps concurrent connections per target. Deliberately small:
	// pgx defaults to max(4, NumCPU), which across a dozen targets can be a
	// meaningful slice of a target's max_connections.
	MaxConns int32
	// MinConns keeps no idle connections by default, so an idle target costs
	// nothing between scrapes.
	MinConns int32

	// StatementTimeout aborts any single query that runs too long. Bloat
	// estimation and catalog scans on very large schemas are the realistic
	// offenders.
	StatementTimeout time.Duration
	// LockTimeout stops a monitoring query from queueing behind someone
	// else's lock, where it would otherwise wait indefinitely while holding a
	// connection.
	LockTimeout time.Duration
	// IdleInTransactionTimeout closes a session that this tool left in a
	// transaction, so a bug here can never pin a target's xmin horizon and
	// block vacuum.
	IdleInTransactionTimeout time.Duration

	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
	ConnectTimeout    time.Duration
}

// DefaultPoolOptions returns conservative limits suitable for watching a
// production database without being noticed.
func DefaultPoolOptions() PoolOptions {
	return PoolOptions{
		MaxConns:                 3,
		MinConns:                 0,
		StatementTimeout:         15 * time.Second,
		LockTimeout:              3 * time.Second,
		IdleInTransactionTimeout: 15 * time.Second,
		MaxConnLifetime:          30 * time.Minute,
		MaxConnIdleTime:          5 * time.Minute,
		HealthCheckPeriod:        1 * time.Minute,
		ConnectTimeout:           5 * time.Second,
	}
}

// millis renders a duration as the whole-millisecond string PostgreSQL's
// timeout GUCs accept. A zero or negative duration becomes "0", which disables
// the timeout — the same meaning PostgreSQL gives it.
func millis(d time.Duration) string {
	if d <= 0 {
		return "0"
	}
	return fmt.Sprintf("%d", d.Milliseconds())
}

// poolConfig turns a DSN plus options into a pgxpool config. The timeouts ride
// along as startup RuntimeParams rather than being applied by a post-connect
// hook, so they are already in force for the very first query on a connection
// and cost no extra round trip.
func poolConfig(dsn string, opts PoolOptions) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}

	cfg.MaxConns = opts.MaxConns
	cfg.MinConns = opts.MinConns
	cfg.MaxConnLifetime = opts.MaxConnLifetime
	cfg.MaxConnIdleTime = opts.MaxConnIdleTime
	cfg.HealthCheckPeriod = opts.HealthCheckPeriod
	cfg.ConnConfig.ConnectTimeout = opts.ConnectTimeout

	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	// Identify ourselves in pg_stat_activity on the target, so a DBA looking
	// at their own server can see exactly who is connected and why.
	cfg.ConnConfig.RuntimeParams["application_name"] = ApplicationName
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = millis(opts.StatementTimeout)
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = millis(opts.LockTimeout)
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] =
		millis(opts.IdleInTransactionTimeout)

	return cfg, nil
}

// ApplicationName is what this tool reports as application_name on every
// connection it opens to a monitored target.
const ApplicationName = "pg-monitoring"
