# Pane breakdown (BEC-229)

Explore and Overview panes draw exact figures over the whole selected period. The
API counts them; the web no longer aggregates a page of raw events (the old group
pane read 200 events and flagged itself "Sampled").

## Endpoint

`GET /api/v1/events/breakdown`, same scope contract as `GET /events`, `/events/schema`
and `/events/facets` (exactly one of `owner`, `scope=all`, `group_id`, `trigger_ids`;
`ScopeResolver` batch authz; unreadable `trigger_ids` come back in
`skipped_trigger_ids`; `truncated` past the trigger cap).

| Param | Meaning |
|-------|---------|
| `dimension` | required: `hour` (0-23), `weekday` (1 = Monday to 7), `@country` (alias of `_geo_country`) or a metadata key |
| `cross` | optional second axis, same values |
| `tz` | IANA zone `hour` and `weekday` are read in, default UTC (400 when unknown) |
| `from`, `to`, `filter` | as facets; range clamped to the last 30 days |
| `limit` | values kept per metadata axis, default 20, max 50; hour and weekday are never cut |
| `measure` | `count` (default) or `sum:<metadata key>` (BEC-312), see "Measure" below |

Response:

- without `cross`: `buckets` (`key`, `count`; natural order for hour and weekday,
  else count desc then key) and `total`, the events carrying the dimension.
  `total - sum(buckets)` is what `limit` cut, so a donut's "other" is exact.
- with `cross`: `pairs` (`key`, `cross_key`, `count`) for the top `limit` values of
  `dimension`; a `null` `cross_key` gathers the cross values beyond `limit`, so the
  sums stay exact. Events lacking either value are not counted. Weekday x hour is
  the punch card.

Only scalar metadata values (non-empty string, number, boolean) form a bucket.

## Measure (BEC-312)

`measure=sum:<key>` gives the sum of a numeric metadata key per value (and per pair)
instead of the number of events, for example the cost of a Claude Code turn per
ticket. `GET /triggers/:id/stats` takes the same parameter per time bucket.

- Response: `buckets[].value` and `pairs[].value` (the sum), `total_value`, `measure`;
  `count` is the number of events summed. `value` and `total_value` are absent with a
  count (count figures keep their shape); the breakdown always returns `measure`. Values are ranked by descending sum (ties by value).
- Bound: sums are clamped to +-1e308 in SQL before the float8 cast (a sum past it reads
  as 1e308), so a huge value can never give a 500 or an Infinity. `total_value` is
  summed in SQL too, so it is exact (0.1 + 0.2 + 0.3 is 0.6).
- A map pane cannot carry a sum (the geo endpoint counts): the pane config is a 400.
- Only JSON numbers are summed: a missing key, a string, `null`, a boolean or an
  object is ignored (not an error, not counted).
- Raw events only: `useAgg` is off with a sum (the rollup holds counts), so `hour` and
  `weekday` read `events` too. Predicates: `trigger_id = ANY(ids)`, `time` range,
  `jsonb_typeof(metadata->$key) = 'number'`. The key is a bound parameter.
- Invalid measure or key (empty, over 128 characters, control character, unknown
  prefix): 400 with a message. A `_` key follows the public-only rule above.
- No migration, no new index: measured below, the existing
  `idx_events_trigger_time_id` and chunk exclusion are enough.

Measured on a disposable TimescaleDB 2.24 / PG 16 container (2M events over 14 days, 1M
on the read trigger, 3 chunks, 7-day window, warm cache, `EXPLAIN (ANALYZE, BUFFERS)`):

| Query | Rows read | Plan | Time |
|-------|-----------|------|------|
| sum per `ticket` (300 values), 7 days | 500k | 2 chunks (the oldest excluded), parallel index scan + seq scan, partial hash aggregate | 296 ms |
| sum per `team_session` (3000 values), 7 days | 500k | same | 424 ms |
| sum per `team_session`, 14 days | 1M | 3 chunks | 880 ms |
| stats sum per hour, 7 days | 500k | same | 137 ms |
| count per `team_session`, 7 days (reference, existing query) | 500k | serial index scans | 1105 ms |

The cost is linear in the events of the trigger over the window, like the count on a
metadata axis. If a trigger reaches several million events per window, a numeric
rollup would be the next step (it would need a migration).

## Rules

- One SQL statement per call over `trigger_id = ANY($ids)`, grouped across the
  whole scope before the limit (never a merge of per-trigger tops).
- Public-only rule (BEC-220/223): when a trigger of the scope is read through its
  public visibility alone, a `dimension`, `cross` or `filter` on a `_` key (and
  `@country`) is a 400. A `_` key is read only when the merged schema exposes it;
  otherwise the result is empty.
- `hour` and `weekday` (without `filter`, whole-hour zones) are read from the hourly aggregate
  `events_hourly` plus the raw edges of the window: same figures, see `events-hourly-aggregate.md`.
- Same per-account concurrency cap and timeout as schema and facets.
- Public panes (OST-427): a manager of a trigger can set `public` on a pane of it
  (`PATCH /panes/:id`, refused when the config uses a `_` key or `@country`, except
  the map). `GET /public/panes/:id/data` runs this same breakdown on the trigger of
  the pane from its stored config, as an anonymous reader (public-only rule above),
  with a per-IP concurrency cap copied from `GET /public/stats`.
- Takedown and lost rights (OST-439): another manager of the trigger can send
  `public: false` to a public pane they do not own. A pane whose owner no longer
  has the manage right is hidden from visitors, checked at read time: nothing is
  written, so it shows again if the right is given back.

## Web

`usePaneBreakdown(scope, config)` feeds `PaneChart` for group and trigger panes
alike (a trigger pane is `trigger_ids=<id>`). The punch card asks weekday x hour,
the heatmap and the stack ask `dimension` x `cross`, everything else `dimension`
alone. The map still reads the geo endpoints.

A pane config can carry `measure` (`sum:<key>`): the builder offers a Measure row
(count, or the sum of a numeric key of the metadata schema), the config is saved with
the pane and sent as `measure`. Figures are formatted with decimals for a sum, and the
map is not offered with one (the geo endpoint only counts).
