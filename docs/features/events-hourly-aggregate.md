# Hourly aggregate of events (BEC-231)

`GET /events/breakdown` (BEC-229) counts raw events: its cost is linear in the rows of the window
(500 triggers over 30 days: 1-2 s, more than ~5M rows risks the 10 s timeout). The `hour` and
`weekday` axes (alone or crossed with each other) are now read from a TimescaleDB continuous
aggregate. The API contract and the figures do not change.

## The view (migration 039)

`events_hourly`: one row per `(bucket = time_bucket('1 hour', time), trigger_id)` with `n = count(*)`.

- `WITH NO DATA`: creating it materialises nothing. The refresh policy fills it in the background.
- Real-time (`materialized_only = false`): what is not materialised yet is aggregated from raw
  events at query time, so figures are exact before, during and after the backfill. Until the first
  policy run the whole window is read raw (as before this change).
- Refresh policy: window `[now - 31 days, now - 1 hour]`, every 15 minutes. The last hour is left to
  the real-time part.
- Retention policy: 45 days (chunks of 7 days), a bit more than the 30 day lookback of breakdowns.
- Not in the key: `_geo_country` (it makes the view as big as the raw table on sparse triggers) and
  every metadata key. Those axes, and any request with a `filter`, stay on raw events.

## Routing (`aggregateRange`, transparent for the handler)

A request reads the view when all hold: no `filter`; `dimension` and `cross` are `hour` or
`weekday`; the window holds at least one whole UTC hour; the zone offset is a whole number of hours
for every hour of the window (Asia/Kolkata, Asia/Kathmandu... go raw: an hour bucket would straddle
two local hours).

The whole hours of the window `[ceil_hour(from), floor_hour(to))` come from the view; the ragged
head and tail (under one hour each) are read from raw events and unioned. The local hour and
weekday are computed from the bucket in the requested zone, as the raw path does from `time`.

## Deletions

A continuous aggregate does not follow deletes by itself: a delete marks its hours invalid, and the
view keeps the old count until they are refreshed (tested: `a plain delete leaves the aggregate
stale`). The mechanism:

- Every path that deletes events calls `refreshEventsHourly` afterwards (`CALL
  refresh_continuous_aggregate` over the policy window, outside any transaction; it only
  recomputes the invalid hours): expiry purge (`DeleteExpired`, BEC-210, also after a partial run),
  account purge (BEC-121) and organization deletion (BEC-178). Failure is logged, not fatal: the
  next policy run does it within 15 minutes.
- Deleting a single trigger cascades to its events without that call: the trigger is gone, nothing
  can query its rows, and the policy removes them within 15 minutes.
- Deletions older than the window (31 days) are not re-materialised, and need not be: breakdowns
  never read beyond 30 days, and the retention policy drops those chunks (at most ~52 days after the
  hour, chunks being 7 days).
- Late writes: an event stamped more than an hour in the past (never produced by ingest, which
  stamps on reception) lands in an hour that may be materialised already and is counted at the next
  policy run only.

## Rollout (with BEC-202)

Independent of `events.id`: the view does not read it. Order:

1. BEC-202 steps a to c as documented in `events-id-cursor.md` (`migrate up --to 35`,
   `backfill-event-ids`, `migrate up`). `migrate up` of step c also applies 039; it only creates an
   empty view and two jobs (sub-second).
2. Run the backfill (step b) before 039 exists: its `UPDATE`s would otherwise flood the
   invalidation log of the view. Following the order above guarantees it.
3. The first policy run materialises 31 days in the background (7 s for 1M events on a laptop
   container; scales with the rows). To start it at once rather than within 15 minutes:
   `SELECT alter_job(job_id, next_start => now()) FROM timescaledb_information.jobs WHERE
   proc_name = 'policy_refresh_continuous_aggregate' AND hypertable_name = 'events_hourly';`
4. Rollback: `migrate down` drops the view and its jobs (nothing else depends on it); the code
   falls back on nothing, so roll the binary back first.

If compression is ever enabled on `events`, check that continuous aggregate refreshes still work
on compressed chunks (supported by TimescaleDB, not tested here).

## Measured

`BEC229_BENCH=1 BEC229_ROWS=n go test -tags=integration ./internal/adapter/storage/postgres/ -run
BreakdownBench -v` (timescale pg16 container, 1000 triggers, 30 days, random times, view filled
before timing). See the ticket for the table. The gain is the number of events per trigger-hour: with
fewer than about one, the view is as large as the raw table and nothing is gained.

## TimescaleDB version

Dev and integration tests run the exact image prod runs, `timescale/timescaledb:2.24.0-pg16`
pinned by digest. It is set in two places, to keep in sync:

- `docker/docker-compose.yml` (dev stack, applied on the next `make dev`)
- `TimescaleDBImage` in `api/internal/testing/testhelpers/db.go` (testcontainers)

Prod is managed by infra (INFRA-25). A TimescaleDB upgrade goes through infra first, then these
two lines, then a full `go test -tags integration ./...`.
