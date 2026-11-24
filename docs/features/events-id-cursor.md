# Events id and (time, id) cursor (BEC-202)

Pagination of `GET /triggers/:id/events` used the bare timestamp of the last event as cursor
(`time < cursor`). Events sharing a timestamp were skipped. The cursor is now the pair
`(time, id)`, with `events.id` as tie-breaker.

## Cursor

- Opaque `"<RFC3339Nano>|<id>"`, returned as `next_cursor`, passed back as `cursor`.
- desc: `time <= $c AND (time, id) < ($c, $i) ORDER BY time DESC, id DESC`. asc mirrors it.
  The explicit `time` bound lets TimescaleDB exclude chunks; the row comparison alone does not.
- Legacy bare RFC3339 cursor: accepted for one version, old behaviour (`time < c` / `time > c`).
  Deprecated, remove with the next minor release.
- `GET /events` only: a cursor older than `to - 30d` (asc) or newer than `to` (desc) is clamped to that bound, so a client cursor cannot widen the 30 day window. The per-trigger endpoint has no lookback cap and keeps the cursor as is.
- An event inserted after a page was served, at a position the cursor already passed (same
  instant, newer id in desc order), does not appear in that pagination.
- The `id` is not exposed in the API. `GetEvents` takes `TriggerIDs` (`trigger_id = ANY`) for
  multi-trigger listing; a single id uses `trigger_id = $1` (see Limits).

## Rollout (order is mandatory)

Migrations 035 to 038 (034 is `034_pane_defaults_applied`, BEC-212, untouched).

| Step | What | How | Lock / duration |
|------|------|-----|-----------------|
| a | 035: `id bigint` nullable, `events_id_seq`, `DEFAULT nextval` | `ostrakon-api migrate up --to 35` | catalog only, ms to ~1 s |
| b | backfill ids of live rows, per day, one transaction per day, then verify and `VACUUM (ANALYZE)` | `ostrakon-api migrate backfill-event-ids` | row locks per day; see timings |
| c | 036 `CHECK NOT VALID` + `VALIDATE` + `SET NOT NULL`; 037 index `(trigger_id, time DESC, id DESC)` built per chunk; 038 drop `idx_events_trigger_id` | `ostrakon-api migrate up` | 036 sub-second at 1M; 037 blocks ingest only on the chunk being indexed |
| d | deploy the binary that reads `id` | normal deploy | none |

- Never run (c) and deploy (d) together: the serving binary refuses to start until the schema is at
  migration 37 with `events.id` NOT NULL (`CheckEventIDsReady`, also checked at query time).
- Deploy the old binary until (c) is done: it keeps ingesting (BulkInsert omits `id`, the default
  fills it).
- `migrate up` / `migrate up --to N>=36` on a populated table with NULL ids is refused before it
  runs (otherwise golang-migrate leaves the database dirty on 036). 036 also raises an exception
  by itself if a NULL id remains.
- Expired rows (`expires_at <= now()`) are deleted by the backfill instead of rewritten: the
  retention worker would delete them anyway, and they could never get an id otherwise.
- The backfill is idempotent and resumable. Re-run it if interrupted.
- No UNIQUE / primary key: a hypertable unique index must include `time`.
- Rollback: `migrate down` step by step (038 restores the old index, 037 drops the new one, 036
  drops NOT NULL, 035 drops column and sequence). Roll the binary back first.

Migration 039 (BEC-231, `events_hourly` aggregate, see `events-hourly-aggregate.md`) is applied by
the same `migrate up` of step c, after the backfill. It creates an empty view (`WITH NO DATA`); a
background policy fills it. Keep the backfill before it.

Migrations 040 (BEC-233, data) to 042 (BEC-234) are applied by the same `migrate up`. 041 adds
`panes.position` and `panes.width` (constant defaults, catalog only) and rewrites the
`pane_updated_at` trigger function; 042 is a data update on the tiny `panes` table (map panes
become full width). None of them is heavy.

### Backfill sizing assumption

The backfill updates one UTC day per transaction, so a very busy day is one big `UPDATE` (long
row locks, a large WAL burst, one big dead-tuple batch). Production holds about 40 triggers and
3.8 MB of events today, so a day is tiny. If a day ever grows (millions of rows), split the loop
by hour (same statement with an hourly `time` range) before running it.

### Why a subcommand for the backfill

A SQL loop in a migration file runs in golang-migrate's single implicit transaction. A
`ostrakon-api migrate backfill-event-ids` command commits per day, reports progress, is testable
(integration test), and needs no `psql` access (the dev and prod databases are not reachable from
the host).

### Index build method

`CREATE INDEX CONCURRENTLY` is refused on a hypertable. 037 is a single statement
`CREATE INDEX ... WITH (timescaledb.transaction_per_chunk)`: one transaction per chunk, so ingest
is blocked only on the chunk being indexed (the newest one), not for the whole build. Keep it a
single statement: in a multi-statement file golang-migrate wraps it in a transaction, where this
option is refused.

## Measured (testcontainers, timescale pg16, 30 days over 5 chunks, 23 triggers)

| Step | 1M rows | 5M rows |
|------|---------|---------|
| a: 035 | 45 ms | 30 ms |
| b: backfill + verify + vacuum | 15.6 s | 95 s |
| c: 036 | 0.43 s | 1.7 s |
| c: 037 plain build (blocks ingest on the whole table) | 0.81 s | 3.8 s |
| c: 037 per chunk (slowest concurrent insert) | 0.83 s (125 ms) | 3.6 s (567 ms) |
| c: 038 | 62 ms | 145 ms |

Numbers come from a laptop container, without production write load: use them as orders of
magnitude. Reproduce with:

```bash
BEC202_BENCH=1 BEC202_ROWS=1000000 go test -tags integration \
  ./internal/adapter/storage/postgres/ -run EventIDRolloutBench -v -timeout 60m
```

## Multi-trigger listing (`GET /events`, step 2)

`GET /events` reads one global `(time, id)` order across the triggers of a scope (see `docs/api.md`).
Access is resolved by `ScopeResolver` (`core/service`): memberships, grants and triggers are loaded
in a constant number of queries (scope=all 3, owner 1-3, group 2-4, trigger_ids 1-3) and checked in
memory with the same function as `AuthorizationService.CanAccessTrigger` (`evalTriggerAccess`), plus
the API key rule `tenant:read:<id>` on organization triggers. BEC-189 is part of it: a tenant member
of any role gets `stats` (and `GetEffectivePermissions` agrees).

### Query shape

Measured on 1M events over 10000 triggers, 30 day window, page 1 and page N, `LIMIT 201`
(`TestEventMultiTriggerBench`, `BEC202_MULTI_BENCH=1`), best of 5:

| Trigger set | `trigger_id = ANY` | LATERAL probe per trigger + merge |
|-------------|--------------------|-----------------------------------|
| 3 rare triggers (3000 rows each) | 23 / 30 ms | 0.9 / 0.9 ms |
| 10 rare triggers | 8.3 / 9.1 ms | 1.7 / 2.9 ms |
| 30 rare triggers | 1.8 / 3.4 ms | 6.0 / 4.6 ms |
| 500 (dense + sparse) | 1.0 / 0.7 ms | 33 / 32 ms |
| 500 sparse | 16 / 21 ms | 28 / 19 ms |
| 10000 | 2.0 / 2.1 ms | 518 / 535 ms |

LATERAL wins for a handful of triggers; its cost grows with the number of probes (each returns up to
`LIMIT` rows to merge). `GetEvents` therefore uses LATERAL up to 16 triggers (`lateralMaxTriggers`,
between the measured 10 and 30) and `= ANY` above. One trigger stays a scalar `trigger_id = $1`.
The worst measured `ANY` case (500 sparse triggers, 16-22 ms, ~15k buffers) is bounded by the call
timeout.

## Limits

- Multi-trigger `trigger_id = ANY(...)` is filtered over the time index: fine for dense triggers,
  but a sparse set of triggers on a busy table scans many rows (23 ms and 22k buffers for 3 rare
  triggers at 1M rows), hence the LATERAL form for small sets above.
- Compression is not enabled on `events`. If it ever is, the backfill `UPDATE` on compressed
  chunks needs decompression first.
