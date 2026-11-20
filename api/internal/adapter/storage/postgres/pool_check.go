package postgres

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
)

// reservedConnections is how many server connections stay free for psql,
// pg_dump and the metrics scraper when sizing the pool.
const reservedConnections = 5

// PoolExceedsServer reports whether a pool of poolMax connections leaves fewer
// than reservedConnections free on a server allowing serverMax.
func PoolExceedsServer(poolMax, serverMax int) bool {
	return poolMax > serverMax-reservedConnections
}

// WarnIfPoolExceedsServer logs a warning when the configured pool max does not
// fit in the server's max_connections. It never fails: an unreadable
// max_connections is logged and ignored.
func (db *DB) WarnIfPoolExceedsServer(ctx context.Context, poolMax int) {
	checkPoolSize(ctx, slog.Default(), poolMax, func(ctx context.Context) (int, error) {
		var raw string
		if err := db.Pool.QueryRow(ctx, "SHOW max_connections").Scan(&raw); err != nil {
			return 0, err
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 0, fmt.Errorf("parse max_connections %q: %w", raw, err)
		}
		return n, nil
	})
}

func checkPoolSize(ctx context.Context, log *slog.Logger, poolMax int, read func(context.Context) (int, error)) {
	serverMax, err := read(ctx)
	if err != nil {
		log.Warn("failed to read postgres max_connections, pool size not checked", "error", err)
		return
	}
	if PoolExceedsServer(poolMax, serverMax) {
		log.Warn("database pool max exceeds the server connection limit minus reserved connections",
			"pool_max", poolMax,
			"server_max_connections", serverMax,
			"reserved", reservedConnections,
		)
	}
}
