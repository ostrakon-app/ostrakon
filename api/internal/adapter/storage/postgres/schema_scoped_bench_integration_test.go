//go:build integration

package postgres_test

// BEC-207: query shapes of the multi-trigger metadata schema and facets, measured
// at 50 and 500 triggers. Measurement code, not a regression test: gated behind
// BEC207_META_BENCH=1, rows in BEC207_ROWS (default 1000000).
//
//	BEC207_META_BENCH=1 go test -tags=integration \
//	  ./internal/adapter/storage/postgres/ -run ScopedMetadataBench -v -timeout 60m

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func TestScopedMetadataBench(t *testing.T) {
	if os.Getenv("BEC207_META_BENCH") != "1" {
		t.Skip("set BEC207_META_BENCH=1")
	}
	n := 1000000
	if v := os.Getenv("BEC207_ROWS"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	// Same distribution as the BEC-202/203 benches: trigger 0 holds 30% of the
	// rows, triggers 1-19 share 40%, the 9980 others share 30% (the sparse long
	// tail), plus 30 "rare" triggers of 3000 rows each. Metadata has 7 keys, with
	// a low-cardinality one (page, 50 values) and a high one (user, 5000 values).
	const triggers = 10000
	ids := make([]uuid.UUID, triggers)
	for i := range ids {
		ids[i] = uuid.New()
	}
	_, err := db.Pool.Exec(ctx, `ALTER TABLE events DROP CONSTRAINT events_trigger_id_fkey`)
	require.NoError(t, err)
	start := time.Now()
	const meta = `jsonb_build_object('kind', 'k' || (g % 7), 'page', '/p' || (g % 50), 'n', g % 1000,
	       'user', 'u' || (g % 5000), 'ok', (g % 2 = 0), '_source_ip', '10.0.' || (g % 250) || '.1', '_geo_country', 'C' || (g % 30))`
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT date_trunc('second', now() - random() * interval '30 days'),
		       CASE WHEN r < 0.3 THEN ($1::uuid[])[1]
		            WHEN r < 0.7 THEN ($1::uuid[])[2 + g % 19]
		            ELSE ($1::uuid[])[21 + g % 9980] END,
		       `+meta+`, now() + interval '60 days'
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
			if i == 0 && os.Getenv("BEC207_PLANS") == "1" {
				t.Logf("plan:\n%s", txt)
			}
		}
		return best, bufs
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

	// --- schema: $1 ids, $2 since
	keysOf := func(sampled string) string {
		return `WITH sampled AS MATERIALIZED (` + sampled + `),
			mk AS (SELECT DISTINCT ON (key) key, jsonb_typeof(value) AS type FROM sampled, jsonb_each(metadata) ORDER BY key, jsonb_typeof(value)),
			sc AS (SELECT COUNT(*) AS total FROM sampled)
			SELECT mk.key, mk.type, sc.total FROM mk CROSS JOIN sc`
	}
	schemaShapes := []struct{ name, sql string }{
		{"LATERAL 1000 per trigger (shipped)", keysOf(`
			SELECT s.metadata FROM unnest($1::uuid[]) AS t(id),
			LATERAL (SELECT metadata FROM events WHERE trigger_id = t.id AND time >= $2 ORDER BY time DESC LIMIT 1000) s`)},
		{"LATERAL 100 per trigger", keysOf(`
			SELECT s.metadata FROM unnest($1::uuid[]) AS t(id),
			LATERAL (SELECT metadata FROM events WHERE trigger_id = t.id AND time >= $2 ORDER BY time DESC LIMIT 100) s`)},
		{"one global sample of 1000 (biased to chatty triggers)", keysOf(`
			SELECT metadata FROM events WHERE trigger_id = ANY($1) AND time >= $2 ORDER BY time DESC LIMIT 1000`)},
		{"row_number() <= 1000 over ANY", keysOf(`
			SELECT metadata FROM (SELECT metadata, row_number() OVER (PARTITION BY trigger_id ORDER BY time DESC) rn
			FROM events WHERE trigger_id = ANY($1) AND time >= $2) r WHERE rn <= 1000`)},
	}
	for _, set := range sets {
		var total int
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE trigger_id = ANY($1) AND time >= now() - interval '30 days'`, set.ids).Scan(&total))
		since := time.Now().Add(-30 * 24 * time.Hour)
		for _, sh := range schemaShapes {
			d, bufs := run(sh.sql, set.ids, since)
			t.Logf("SCHEMA [%s, %d rows in 30d] %s: %s (%s)", set.name, total, sh.name, d.Round(10*time.Microsecond), bufs)
		}
	}

	// --- facets: $1 ids, $2 from, $3 to, $4 field
	facetShapes := func() []struct{ name, sql string } {
		return []struct{ name, sql string }{
			{"summary (shipped)", `
				SELECT COUNT(*), COUNT(*) FILTER (WHERE metadata ? $4),
				       MIN((metadata->>$4)::numeric) FILTER (WHERE jsonb_typeof(metadata->$4) = 'number'),
				       MAX((metadata->>$4)::numeric) FILTER (WHERE jsonb_typeof(metadata->$4) = 'number')
				FROM events WHERE trigger_id = ANY($1) AND time >= $2 AND time <= $3`},
			{"top 50 (shipped)", `
				SELECT metadata->$4 AS value, COUNT(*) AS count FROM events
				WHERE trigger_id = ANY($1) AND time >= $2 AND time <= $3
				  AND jsonb_typeof(metadata->$4) IN ('string', 'number', 'boolean')
				GROUP BY value ORDER BY count DESC, value ASC LIMIT 50`},
		}
	}
	windows := []struct{ name, from string }{
		{"24h", "now() - interval '24 hours'"},
		{"30d", "now() - interval '30 days'"},
	}
	for _, set := range sets {
		for _, w := range windows {
			var fromT time.Time
			require.NoError(t, db.Pool.QueryRow(ctx, `SELECT `+w.from).Scan(&fromT))
			var total int
			require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE trigger_id = ANY($1) AND time >= $2`, set.ids, fromT).Scan(&total))
			for _, field := range []string{"page", "user"} {
				for _, sh := range facetShapes() {
					d, bufs := run(sh.sql, set.ids, fromT, time.Now(), field)
					t.Logf("FACETS [%s] [%s, %d rows] field=%s %s: %s (%s)", set.name, w.name, total, field, sh.name, d.Round(10*time.Microsecond), bufs)
				}
			}
		}
	}
}
