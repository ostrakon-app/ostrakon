//go:build integration

package postgres_test

// BEC-229 (and BEC-231: aggregate vs raw timings): plan and timing of GET /events/breakdown's statements. Measurement
// code, not a regression test: gated behind BEC229_BENCH=1, rows in BEC229_ROWS
// (default 1000000), BEC229_PLANS=1 prints the plans. The statements run are the
// ones the repository sends (captured by a pgx tracer), not a copy.
//
//	BEC229_BENCH=1 BEC229_PLANS=1 go test -tags=integration \
//	  ./internal/adapter/storage/postgres/ -run BreakdownBench -v -timeout 60m

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

type lastStatement struct {
	mu   sync.Mutex
	sql  string
	args []any
}

func (l *lastStatement) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	l.mu.Lock()
	l.sql, l.args = d.SQL, d.Args
	l.mu.Unlock()
	return ctx
}

func (l *lastStatement) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestBreakdownBench(t *testing.T) {
	if os.Getenv("BEC229_BENCH") != "1" {
		t.Skip("set BEC229_BENCH=1")
	}
	n := 1000000
	if v := os.Getenv("BEC229_ROWS"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	const triggers = 1000
	ids := make([]uuid.UUID, triggers)
	for i := range ids {
		ids[i] = uuid.New()
	}
	_, err := db.Pool.Exec(ctx, `ALTER TABLE events DROP CONSTRAINT events_trigger_id_fkey`)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT date_trunc('second', now() - random() * interval '30 days'), ($1::uuid[])[1 + g % $3],
		       jsonb_build_object('kind', 'k' || (g % 7), 'page', '/p' || (g % 50), 'user', 'u' || (g % 5000),
		                          '_geo_country', 'C' || (g % 30)), now() + interval '60 days'
		FROM generate_series(1, $2) g`, ids, n, triggers)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, `ANALYZE events`)
	require.NoError(t, err)
	// BEC-231: fill the hourly aggregate the way the policy would, then time every case
	// on both paths ("raw" skips the aggregate).
	started := time.Now()
	_, err = db.Pool.Exec(ctx, `CALL refresh_continuous_aggregate('events_hourly', now() - interval '31 days', date_trunc('hour', now() - interval '1 hour'))`)
	require.NoError(t, err)
	t.Logf("materialised events_hourly in %v", time.Since(started).Round(time.Millisecond))
	_, err = db.Pool.Exec(ctx, `ANALYZE`)
	require.NoError(t, err)

	cfg, err := pgxpool.ParseConfig(db.DSN)
	require.NoError(t, err)
	rec := &lastStatement{}
	cfg.ConnConfig.Tracer = rec
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	repo := postgres.NewEventRepository(&postgres.DB{Pool: pool})
	rawRepo := postgres.NewEventRepository(&postgres.DB{Pool: pool}).RawBreakdown()

	re := regexp.MustCompile(`Execution Time: ([0-9.]+) ms`)
	cases := []struct {
		name  string
		ids   []uuid.UUID
		from  string
		q     port.ScopedBreakdownQuery
		cross bool
	}{
		{"20 triggers, 7d, page (50 values)", ids[:20], "now-168h", port.ScopedBreakdownQuery{Dimension: "page"}, false},
		{"20 triggers, 7d, user (5000 values)", ids[:20], "now-168h", port.ScopedBreakdownQuery{Dimension: "user"}, false},
		{"20 triggers, 7d, hour", ids[:20], "now-168h", port.ScopedBreakdownQuery{Dimension: "hour"}, false},
		{"20 triggers, 7d, weekday x hour (punchcard)", ids[:20], "now-168h", port.ScopedBreakdownQuery{Dimension: "weekday", Cross: "hour"}, true},
		{"20 triggers, 7d, page x kind", ids[:20], "now-168h", port.ScopedBreakdownQuery{Dimension: "page", Cross: "kind"}, true},
		{"500 triggers, 30d, page", ids[:500], "now-720h", port.ScopedBreakdownQuery{Dimension: "page"}, false},
		{"500 triggers, 30d, user x page (worst case, 250000 pairs)", ids[:500], "now-720h", port.ScopedBreakdownQuery{Dimension: "user", Cross: "page"}, true},
		{"1000 triggers, 30d, weekday x hour", ids, "now-720h", port.ScopedBreakdownQuery{Dimension: "weekday", Cross: "hour"}, true},
		{"500 triggers, 30d, hour", ids[:500], "now-720h", port.ScopedBreakdownQuery{Dimension: "hour"}, false},
		{"500 triggers, 30d, @country (raw by design)", ids[:500], "now-720h", port.ScopedBreakdownQuery{Dimension: "_geo_country"}, false},
	}
	for _, tc := range cases {
		q := tc.q
		q.TriggerIDs, q.From, q.To, q.Timezone, q.Limit = tc.ids, tc.from, "now", "Europe/Paris", 20
		started := time.Now()
		_, err := repo.GetScopedBreakdown(ctx, q)
		require.NoError(t, err)
		wall := time.Since(started)
		started = time.Now()
		_, rawErr := rawRepo.GetScopedBreakdown(ctx, q) // may hit the 10 s timeout on big volumes
		rawWall := time.Since(started).Round(time.Millisecond).String()
		if rawErr != nil {
			rawWall = "failed after " + rawWall + ": " + rawErr.Error()
		}

		rec.mu.Lock()
		sql, args := rec.sql, rec.args
		rec.mu.Unlock()
		rows, err := db.Pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, args...)
		require.NoError(t, err)
		var plan string
		for rows.Next() {
			var l string
			require.NoError(t, rows.Scan(&l))
			plan += l + "\n"
		}
		rows.Close()
		m := re.FindStringSubmatch(plan)
		require.NotNil(t, m, plan)
		t.Logf("%s: %sms executing (%v with the round trip; raw events only: %s)", tc.name, m[1], wall.Round(time.Millisecond), rawWall)
		if os.Getenv("BEC229_PLANS") == "1" {
			t.Logf("plan:\n%s", plan)
		}
	}
}
