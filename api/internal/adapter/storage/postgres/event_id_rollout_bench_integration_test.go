//go:build integration

package postgres_test

// BEC-202 rollout timings on a populated events table. Measurement code, not a
// regression test: gated behind BEC202_BENCH=1, rows in BEC202_ROWS
// (default 1000000).
//
//	BEC202_BENCH=1 BEC202_ROWS=5000000 go test -tags=integration \
//	  ./internal/adapter/storage/postgres/ -run EventIDRolloutBench -v -timeout 60m

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func TestEventIDRolloutBench(t *testing.T) {
	if os.Getenv("BEC202_BENCH") != "1" {
		t.Skip("set BEC202_BENCH=1")
	}
	n := 1000000
	if v := os.Getenv("BEC202_ROWS"); v != "" {
		n, _ = strconv.Atoi(v)
	}

	db := testhelpers.NewTestDBAt(t, 34)
	ctx := context.Background()
	owner := newIntegrationAccount(t, postgres.NewAccountRepository(db.DB), "bec202bench")
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	var trs []uuid.UUID
	for i := 0; i < 23; i++ {
		tr := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, fmt.Sprintf("bench-%d", i), domain.VisibilityPrivate)
		trs = append(trs, tr.ID)
	}

	exec := func(sql string, args ...any) time.Duration {
		t.Helper()
		start := time.Now()
		_, err := db.Pool.Exec(ctx, sql, args...)
		require.NoError(t, err, sql)
		return time.Since(start)
	}
	scalar := func(sql string) string {
		var s string
		require.NoError(t, db.Pool.QueryRow(ctx, sql).Scan(&s))
		return s
	}

	// Same shape as the BEC-206 spike: 30 days, ~200 B metadata, trigger 0 holds 30%.
	d := exec(`
		INSERT INTO events (time, trigger_id, metadata, expires_at)
		SELECT date_trunc('second', now() - random() * interval '30 days'),
		       ($1::uuid[])[1 + CASE WHEN random() < 0.3 THEN 0 ELSE g % 20 END],
		       jsonb_build_object('kind', 'k' || (g % 7), '_source_ip', '203.0.113.' || (g % 250),
		         '_user_agent', 'Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 Chrome/120.0',
		         '_geo_country', 'FR', '_geo_city', 'Rennes', '_geo_lat', 48.11, '_geo_lon', -1.68,
		         '_timestamp', now()),
		       now() + interval '60 days'
		FROM generate_series(1, $2) g`, trs[:20], n)
	t.Logf("seed %d rows: %v", n, d.Round(time.Millisecond))
	exec(`INSERT INTO events (time, trigger_id, metadata, expires_at)
	      SELECT date_trunc('second', now() - random() * interval '30 days'), t, '{"kind":"rare"}', now() + interval '60 days'
	      FROM unnest($1::uuid[]) t, generate_series(1, 2000)`, trs[20:])
	exec(`ANALYZE events`)
	t.Logf("chunks=%s", scalar(`SELECT count(*)::text FROM show_chunks('events')`))

	// (a)
	start := time.Now()
	require.NoError(t, db.DB.MigrateTo(35))
	t.Logf("(a) migration 035: %v", time.Since(start).Round(time.Millisecond))

	// (b)
	start = time.Now()
	require.NoError(t, db.DB.BackfillEventIDs(ctx, nil))
	t.Logf("(b) backfill + verify + vacuum: %v", time.Since(start).Round(time.Millisecond))

	// (c) 036
	start = time.Now()
	require.NoError(t, db.DB.MigrateTo(36))
	t.Logf("(c) migration 036 (CHECK NOT VALID, VALIDATE, SET NOT NULL): %v", time.Since(start).Round(time.Millisecond))

	// Index build, plain vs per-chunk, while a writer inserts one row at a time
	// into the newest chunk. The writer's slowest insert is the ingest stall.
	ingestStall := func(label string, build func()) {
		stop := make(chan struct{})
		var wg sync.WaitGroup
		var worst time.Duration
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				s := time.Now()
				_, err := db.Pool.Exec(ctx, `INSERT INTO events (time, trigger_id, metadata, expires_at) VALUES (now(), $1, '{}', now() + interval '1 day')`, trs[0])
				if err == nil && time.Since(s) > worst {
					worst = time.Since(s)
				}
				time.Sleep(2 * time.Millisecond)
			}
		}()
		time.Sleep(200 * time.Millisecond)
		s := time.Now()
		build()
		total := time.Since(s)
		close(stop)
		wg.Wait()
		t.Logf("[%s] build %v, slowest concurrent single-row insert %v", label, total.Round(time.Millisecond), worst.Round(time.Millisecond))
	}

	ingestStall("plain CREATE INDEX (one statement, whole table)", func() {
		exec(`CREATE INDEX idx_events_plain ON events (trigger_id, time DESC, id DESC)`)
	})
	exec(`DROP INDEX idx_events_plain`)

	ingestStall("migration 037: transaction_per_chunk", func() {
		require.NoError(t, db.DB.MigrateTo(37))
	})
	t.Logf("index size %s, old index size %s",
		scalar(`SELECT pg_size_pretty(hypertable_index_size('idx_events_trigger_time_id'))`),
		scalar(`SELECT pg_size_pretty(hypertable_index_size('idx_events_trigger_id'))`))

	start = time.Now()
	require.NoError(t, db.DB.MigrateTo(38))
	t.Logf("migration 038 (drop old index): %v", time.Since(start).Round(time.Millisecond))
	exec(`ANALYZE events`)

	// Page-N query, multi-trigger ANY, with the new index.
	repo := postgres.NewEventRepository(db.DB)
	require.NoError(t, repo.CheckEventIDsReady(ctx))
	explain := func(label, sql string, args ...any) {
		rows, err := db.Pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+sql, args...)
		require.NoError(t, err)
		defer rows.Close()
		var sb strings.Builder
		for rows.Next() {
			var l string
			require.NoError(t, rows.Scan(&l))
			sb.WriteString("    " + l + "\n")
		}
		t.Logf("EXPLAIN [%s]\n%s", label, sb.String())
	}
	sets := []struct {
		name string
		ids  []uuid.UUID
		off  int
	}{
		{"dense 5 triggers", trs[:5], 5000},
		{"rare 3 triggers", trs[20:23], 1500},
		{"single dense trigger", trs[:1], 20000},
		{"single rare trigger", trs[20:21], 1500},
	}
	const inRange = `time >= now() - interval '31 days' AND time <= now()`
	for _, set := range sets {
		var ct time.Time
		var ci int64
		require.NoError(t, db.Pool.QueryRow(ctx,
			`SELECT time, id FROM events WHERE trigger_id = ANY($1) AND `+inRange+` ORDER BY time DESC, id DESC OFFSET $2 LIMIT 1`, set.ids, set.off).Scan(&ct, &ci))
		cursor := `AND time <= $2 AND (time, id) < ($2, $3)`
		if len(set.ids) == 1 {
			explain(set.name+" page N, repository query (scalar trigger_id)",
				`SELECT id, time, trigger_id, metadata, expires_at FROM events WHERE trigger_id = $1 AND `+inRange+` `+cursor+` ORDER BY time DESC, id DESC LIMIT 101`, set.ids[0], ct, ci)
			continue
		}
		explain(set.name+" page N, repository query (trigger_id = ANY)",
			`SELECT id, time, trigger_id, metadata, expires_at FROM events WHERE trigger_id = ANY($1) AND `+inRange+` `+cursor+` ORDER BY time DESC, id DESC LIMIT 101`, set.ids, ct, ci)
		explain(set.name+" page N, ALTERNATIVE one index probe per trigger (LATERAL) then merge",
			`SELECT e.* FROM unnest($1::uuid[]) AS t(tid), LATERAL (
			   SELECT id, time, trigger_id, metadata, expires_at FROM events
			   WHERE trigger_id = t.tid AND `+inRange+` `+cursor+` ORDER BY time DESC, id DESC LIMIT 101) e
			 ORDER BY e.time DESC, e.id DESC LIMIT 101`, set.ids, ct, ci)
	}
}
