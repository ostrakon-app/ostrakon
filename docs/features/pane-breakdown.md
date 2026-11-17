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

Response:

- without `cross`: `buckets` (`key`, `count`; natural order for hour and weekday,
  else count desc then key) and `total`, the events carrying the dimension.
  `total - sum(buckets)` is what `limit` cut, so a donut's "other" is exact.
- with `cross`: `pairs` (`key`, `cross_key`, `count`) for the top `limit` values of
  `dimension`; a `null` `cross_key` gathers the cross values beyond `limit`, so the
  sums stay exact. Events lacking either value are not counted. Weekday x hour is
  the punch card.

Only scalar metadata values (non-empty string, number, boolean) form a bucket.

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

## Web

`usePaneBreakdown(scope, config)` feeds `PaneChart` for group and trigger panes
alike (a trigger pane is `trigger_ids=<id>`). The punch card asks weekday x hour,
the heatmap and the stack ask `dimension` x `cross`, everything else `dimension`
alone. The map still reads the geo endpoints.
