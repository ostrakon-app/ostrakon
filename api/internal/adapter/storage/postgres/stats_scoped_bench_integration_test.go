//go:build integration

package postgres_test

// BEC-203: query shape of the multi-trigger stats, measured at 50 and 500
// triggers. Measurement code, not a regression test: gated behind
// BEC203_STATS_BENCH=1, rows in BEC203_ROWS (default 1000000).
//
//	BEC203_STATS_BENCH=1 go test -tags=integration \
//	  ./internal/adapter/storage/postgres/ -run ScopedStatsBench -v -timeout 60m

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

func TestScopedStatsBench(t *testing.T) {
	if os.Getenv("BEC203_STATS_BENCH") != "1" {
		t.Skip("set BEC203_STATS_BENCH=1")
	}
	n := 1000000
	if v := os.Getenv("BEC203_ROWS"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	// Same dataset as the BEC-202 bench: trigger 0 holds 30% of the rows, triggers
	// 1-19 share 40%, the 9980 others share 30% (the sparse long tail), plus 30
	// "rare" triggers of 3000 rows each.
	const triggers = 10000
	ids := make([]uuid.UUID, triggers)
	for i := range ids {
		ids[i] = uuid.New()
	}
	_, err := db.Pool.Exec(ctx, `ALTER TABLE events DROP CONSTRAINT events_trigger_id_fkey`)
	require.NoError(t, err)
	start := time.Now()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT date_trunc('second', now() - random() * interval '30 days'),
		       CASE WHEN r < 0.3 THEN ($1::uuid[])[1]
		            WHEN r < 0.7 THEN ($1::uuid[])[2 + g % 19]
		            ELSE ($1::uuid[])[21 + g % 9980] END,
		       jsonb_build_object('kind', 'k' || (g % 7)),
		       now() + interval '60 days'
		FROM (SELECT g, random() AS r FROM generate_series(1, $2) g) s`, ids, n)
	require.NoError(t, err)
	rare := make([]uuid.UUID, 30)
	for i := range rare {
		rare[i] = uuid.New()
	}
	_, err = db.Pool.Exec(ctx, `INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT date_trunc('second', now() - random() * interval '30 days'), t, '{"kind":"rare"}', now() + interval '60 days'
		FROM unnest($1::uuid[]) t, generate_series(1, 3000)`, rare)
	require.NoError(t, err)
	_, err = db.Pool.Exec(ctx, `ANALYZE events`)
	require.NoError(t, err)
	t.Logf("seeded %d rows over %d triggers in %v", n, triggers, time.Since(start).Round(time.Second))

	// $1 interval, $2 ids, $3 from, $4 to.
	const where = `trigger_id = ANY($2) AND time >= $3 AND time <= $4`
	shapes := []struct{ name, sql string }{
		{"ANY grouped (shipped, with per-trigger cap window)", `
			SELECT trigger_id, bucket, cnt FROM (
				SELECT trigger_id, bucket, cnt, row_number() OVER (PARTITION BY trigger_id ORDER BY bucket) AS rn
				FROM (SELECT trigger_id, time_bucket($1::interval, time) AS bucket, COUNT(*) AS cnt
				      FROM events WHERE ` + where + ` GROUP BY trigger_id, bucket) g) r
			WHERE rn <= 10000 ORDER BY trigger_id, bucket LIMIT 200001`},
		{"ANY grouped, no window function", `
			SELECT trigger_id, time_bucket($1::interval, time) AS bucket, COUNT(*) AS cnt
			FROM events WHERE ` + where + ` GROUP BY trigger_id, bucket ORDER BY trigger_id, bucket`},
		{"LATERAL per trigger", `
			SELECT t.tid, g.bucket, g.cnt FROM unnest($2::uuid[]) AS t(tid),
			LATERAL (SELECT time_bucket($1::interval, time) AS bucket, COUNT(*) AS cnt
			         FROM events WHERE trigger_id = t.tid AND time >= $3 AND time <= $4
			         GROUP BY bucket ORDER BY bucket LIMIT 10000) g
			ORDER BY t.tid, g.bucket`},
	}
	sets := []struct {
		name string
		ids  []uuid.UUID
	}{
		{"50 triggers (dense + sparse)", ids[:50]},
		{"50 sparse triggers", ids[1000:1050]},
		{"30 rare triggers (3000 rows each)", rare},
		{"500 triggers (dense + sparse)", ids[:500]},
		{"500 sparse triggers", ids[1000:1500]},
		{"10000 triggers (scope=all)", ids},
	}
	windows := []struct{ name, interval string }{
		{"7d / 1h", "1 hour"},
		{"30d / 1d", "1 day"},
	}

	re := regexp.MustCompile(`Execution Time: ([0-9.]+) ms`)
	bufRe := regexp.MustCompile(`Buffers: shared (?:hit=(\d+))?(?: read=(\d+))?`)
	run := func(sql string, args ...any) (time.Duration, string) {
		var best time.Duration
		var bufs string
		for i := 0; i < 5; i++ {
			rows, err := db.Pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, args...)
			require.NoError(t, err)
			var txt string
			for rows.Next() {
				var l string
				require.NoError(t, rows.Scan(&l))
				txt += l + "\n"
			}
			rows.Close()
			m := re.FindStringSubmatch(txt)
			require.NotNil(t, m, txt)
			ms, _ := strconv.ParseFloat(m[1], 64)
			d := time.Duration(ms * float64(time.Millisecond))
			if i == 0 || d < best {
				best = d
				if b := bufRe.FindStringSubmatch(txt); b != nil {
					bufs = "buffers hit=" + b[1] + " read=" + b[2]
				}
			}
			if i == 0 && os.Getenv("BEC203_PLANS") == "1" {
				t.Logf("plan:\n%s", txt)
			}
		}
		return best, bufs
	}

	for _, set := range sets {
		var total int
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE trigger_id = ANY($1) AND time >= now() - interval '30 days'`, set.ids).Scan(&total))
		for _, w := range windows {
			from := "now() - interval '7 days'"
			if w.name == "30d / 1d" {
				from = "now() - interval '30 days'"
			}
			var fromT time.Time
			require.NoError(t, db.Pool.QueryRow(ctx, `SELECT `+from).Scan(&fromT))
			for _, sh := range shapes {
				d, bufs := run(sh.sql, w.interval, set.ids, fromT, time.Now())
				t.Logf("[%s, %d rows in 30d] [%s] %s: %s (%s)", set.name, total, w.name, sh.name, d.Round(10*time.Microsecond), bufs)
			}
		}
	}
}
