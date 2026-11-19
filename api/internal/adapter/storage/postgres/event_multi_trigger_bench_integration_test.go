//go:build integration

package postgres_test

// BEC-202 step 2: query shape of the multi-trigger event listing, measured at
// 500 and 10000 triggers. Measurement code, not a regression test: gated
// behind BEC202_MULTI_BENCH=1, rows in BEC202_ROWS (default 1000000).
//
//	BEC202_MULTI_BENCH=1 go test -tags=integration \
//	  ./internal/adapter/storage/postgres/ -run EventMultiTriggerBench -v -timeout 60m

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

func TestEventMultiTriggerBench(t *testing.T) {
	if os.Getenv("BEC202_MULTI_BENCH") != "1" {
		t.Skip("set BEC202_MULTI_BENCH=1")
	}
	n := 1000000
	if v := os.Getenv("BEC202_ROWS"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	// 10000 trigger ids, no trigger rows needed (events has no FK). Trigger 0
	// holds 30% of the rows, triggers 1-19 share 40%, the 9980 others share the
	// last 30% (about 30 rows each: the sparse long tail).
	const triggers = 10000
	ids := make([]uuid.UUID, triggers)
	for i := range ids {
		ids[i] = uuid.New()
	}
	// Bench only: skip 10000 trigger rows, the planner does not care about the FK.
	_, err := db.Pool.Exec(ctx, `ALTER TABLE events DROP CONSTRAINT events_trigger_id_fkey`)
	require.NoError(t, err)
	start := time.Now()
	_, err = db.Pool.Exec(ctx, `
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT date_trunc('second', now() - random() * interval '30 days'),
		       CASE WHEN r < 0.3 THEN ($1::uuid[])[1]
		            WHEN r < 0.7 THEN ($1::uuid[])[2 + g % 19]
		            ELSE ($1::uuid[])[21 + g % 9980] END,
		       jsonb_build_object('kind', 'k' || (g % 7), '_source_ip', '203.0.113.' || (g % 250),
		         '_user_agent', 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120.0',
		         '_geo_country', 'FR', '_geo_city', 'Rennes'),
		       now() + interval '60 days'
		FROM (SELECT g, random() AS r FROM generate_series(1, $2) g) s`, ids, n)
	require.NoError(t, err)
	// 30 "rare" triggers with 3000 rows each: the step 1 pathology (a few triggers
	// that are small next to the table, so ANY walks the time index).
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

	const cols = `id, time, trigger_id, metadata, expires_at`
	const rng = `time >= now() - interval '30 days' AND time <= now()`
	const cursor = ` AND time <= $2 AND (time, id) < ($2, $3)`
	shapes := []struct{ name, sql string }{
		{"ANY", `SELECT ` + cols + ` FROM events WHERE trigger_id = ANY($1) AND ` + rng + `%s ORDER BY time DESC, id DESC LIMIT 201`},
		{"LATERAL", `SELECT e.* FROM unnest($1::uuid[]) AS t(tid), LATERAL (
			SELECT ` + cols + ` FROM events WHERE trigger_id = t.tid AND ` + rng + `%s
			ORDER BY time DESC, id DESC LIMIT 201) e ORDER BY e.time DESC, e.id DESC LIMIT 201`},
	}
	sets := []struct {
		name string
		ids  []uuid.UUID
	}{
		{"3 triggers (1 dense + 2 sparse)", []uuid.UUID{ids[0], ids[100], ids[200]}},
		{"3 sparse triggers", ids[100:103]},
		{"3 rare triggers (3000 rows each)", rare[:3]},
		{"10 rare triggers", rare[:10]},
		{"30 rare triggers", rare},
		{"500 triggers (dense + sparse)", ids[:500]},
		{"500 sparse triggers", ids[1000:1500]},
		{"10000 triggers", ids},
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
		}
		return best, bufs
	}

	for _, set := range sets {
		var total int
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE trigger_id = ANY($1) AND `+rng, set.ids).Scan(&total))
		offset := min(5000, total/2)
		var ct time.Time
		var ci int64
		require.NoError(t, db.Pool.QueryRow(ctx,
			`SELECT time, id FROM events WHERE trigger_id = ANY($1) AND `+rng+` ORDER BY time DESC, id DESC OFFSET `+strconv.Itoa(offset)+` LIMIT 1`, set.ids).Scan(&ct, &ci))
		var out []string
		for _, sh := range shapes {
			first, fb := run(fmt.Sprintf(sh.sql, ""), set.ids)
			pageN, nb := run(fmt.Sprintf(sh.sql, cursor), set.ids, ct, ci)
			out = append(out, sh.name+": first page "+first.Round(10*time.Microsecond).String()+" ("+fb+"), page N "+pageN.Round(10*time.Microsecond).String()+" ("+nb+")")
		}
		sort.Strings(out)
		for _, l := range out {
			t.Logf("[%s] %s", set.name, l)
		}
	}
}
