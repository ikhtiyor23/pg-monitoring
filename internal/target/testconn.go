package target

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// TestConn opens a single short-lived connection to dsn, runs SELECT version(),
// and returns the reported server version string. It uses a ~5s timeout so a
// bad host does not block indefinitely.
//
// It applies the same identification and connect bound as a monitoring pool, so
// a connectivity test is as visible on the target as normal monitoring traffic.
func TestConn(ctx context.Context, dsn string) (serverVersion string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return "", err
	}
	cfg.ConnectTimeout = DefaultPoolOptions().ConnectTimeout
	if cfg.RuntimeParams == nil {
		cfg.RuntimeParams = map[string]string{}
	}
	cfg.RuntimeParams["application_name"] = ApplicationName

	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)

	if err := conn.QueryRow(ctx, "SELECT version()").Scan(&serverVersion); err != nil {
		return "", err
	}
	return serverVersion, nil
}
