package target

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// TestConn opens a single short-lived connection to dsn, runs SELECT version(),
// and returns the reported server version string. It uses a ~5s timeout so a
// bad host does not block indefinitely.
func TestConn(ctx context.Context, dsn string) (serverVersion string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return "", err
	}
	defer conn.Close(ctx)

	if err := conn.QueryRow(ctx, "SELECT version()").Scan(&serverVersion); err != nil {
		return "", err
	}
	return serverVersion, nil
}
