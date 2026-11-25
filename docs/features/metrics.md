# Metrics

`GET /metrics` serves Prometheus metrics (optionally behind `server.metrics_secret`). Every name starts with `ostrakon_` (it was `becounted_` before BEC-335: dashboards and alert rules written against the old prefix must be updated, the old names are not emitted). Source: `api/internal/telemetry`. Dashboards (INFRA-28) are built from this page.

## Cardinality rule

- No label carries an account, tenant, trigger, group or session id, an email, an IP, a path parameter or anything else derived from a user. A label takes its value from a closed set, listed below.
- The `Record*` functions fold any value outside the set into a fixed bucket (`error` / `other` / `unknown`), so a new call site cannot grow a label.
- SSE subscriptions are exported as totals (`ostrakon_sse_subscriptions`, `ostrakon_sse_subscribed_triggers`), never per trigger. A test fails if any registered metric carries an identifying label name.

## Collection

| Kind | When it is computed |
|------|---------------------|
| Counter / histogram | At the event, in the request path. |
| Pool collector | At scrape time, from `pgxpool.Stat()` (in memory, no query). |
| Business gauges, `cagg_*` | By one periodic collector, every `metrics.collect_interval` (default `5m`, min `10s`, `config.yaml` only). A scrape serves the last values and never queries the database. |

Business gauges are collected by every API instance and are identical across instances: aggregate with `max` or `avg`, never `sum`.

Collector failure: logged (`failed to collect business metrics, keeping previous values`), the previous values stay, `/metrics` keeps answering. Before the first successful collection the business gauges are absent, not 0. `ostrakon_metrics_collector_last_success_timestamp_seconds` tells how stale they are (alert on `time() - ... > 3 * interval`).

## Auth

| Metric | Type | Labels | Meaning |
|--------|------|--------|---------|
| `ostrakon_auth_login_total` | counter | `result`: `ok`, `bad_credentials`, `error` | Login attempts. `bad_credentials` is an unknown or wrong OSP, or an account being deleted (same answer to the client). `error` is a server-side failure. |
| `ostrakon_auth_register_total` | counter | `result`: `ok`, `error` | Registrations. `error` is any server-side failure (OSP generation, hashing, insert). There is no `conflict` or `invalid`: register takes no input, so neither can happen. |
| `ostrakon_auth_refresh_total` | counter | `result`: `ok`, `invalid`, `expired`, `reuse`, `error` | Refresh token exchanges. `invalid`: unknown, revoked, session-revoked token or deleted account. `expired`: token past its expiry. `reuse`: a rotated token replayed outside the grace window (family revoked, possible theft). `error`: server-side failure. |
| `ostrakon_auth_osp_rotations_total` | counter | none | Committed OSP rotations. |
| `ostrakon_auth_logout_all_total` | counter | none | Committed logout-all requests. |
| `ostrakon_auth_account_deleted_total` | counter | none | Account deletions accepted. The purge itself runs later in the background. |
| `ostrakon_auth_active_sessions` | gauge | none | Live refresh tokens: not expired, not revoked, not rotated away. One per signed-in session. Collector. |

No `rate_limited` result on logins, by decision. The limiter is one IP-based middleware on the whole `/auth` group (register, login and refresh share it) that answers `429` before the auth service runs. Counting it per route would mean matching the request path in the middleware, which is neither cheap nor clean. Read it from `ostrakon_http_requests_total{path="/api/v1/auth/login",status="429"}`.

## Business gauges (collector)

| Metric | Type | Labels | Meaning |
|--------|------|--------|---------|
| `ostrakon_accounts` | gauge | `plan`: `free`, `premium`, `enterprise`, `admin` | Accounts not pending deletion, per plan. The spec lists free and premium; `enterprise` and `admin` plans exist in the schema, so they are kept. Every plan is always present (0 when empty). The reserved system account is excluded. |
| `ostrakon_accounts_pending_deletion` | gauge | none | Accounts whose deletion was requested and is not purged yet. |
| `ostrakon_triggers` | gauge | none | Triggers. Includes the global triggers of the system account. |
| `ostrakon_triggers_by_visibility` | gauge | `visibility`: `private`, `public` | The same triggers split by visibility (extra). |
| `ostrakon_groups` | gauge | none | Trigger groups. |
| `ostrakon_tenants` | gauge | none | Tenants. |
| `ostrakon_tenant_members` | gauge | none | Tenant memberships (one row per account and tenant). |
| `ostrakon_invitations_pending` | gauge | none | Tenant invitations plus trigger invitations that are neither used nor expired. |
| `ostrakon_api_keys` | gauge | none | API keys. |
| `ostrakon_events_last_24h` | gauge | none | Events whose hour bucket starts within the last 24 hours, read from the `events_hourly` aggregate (so hour-aligned, about 24 to 25 hours). |
| `ostrakon_metrics_collector_last_success_timestamp_seconds` | gauge | none | Unix time of the last successful collection of the gauges above. |

`ostrakon_quota_rejections_total` (counter, labels `plan`, `kind`) counts what a quota refused:

| Label | Values |
|-------|--------|
| `plan` | `free`, `premium`, `enterprise`, `admin`, `unknown` |
| `kind` | `public_events` (public event quota of a trigger, hourly or daily), `triggers` (trigger count limit of the plan), `tenants` (tenant count limit of the plan) |

`public_events` counts events refused (a batch of 5 with room for 2 adds 3) and always has `plan="unknown"`: resolving the owner's plan would add a database read to every rejected request. `triggers` and `tenants` count 1 per refused creation, with the plan of the account (or tenant) that hit the limit.

## Dependencies

### Database pool

Collected at scrape time from `pgxpool.Stat()`. Gauges are the instantaneous state; the `_total` ones are the pool's own cumulative totals exposed as counters, so use `rate()` / `increase()`.

| Metric | Type | Meaning |
|--------|------|---------|
| `ostrakon_db_pool_acquired_conns` | gauge | Connections checked out. |
| `ostrakon_db_pool_idle_conns` | gauge | Idle connections. |
| `ostrakon_db_pool_total_conns` | gauge | Acquired + idle + being opened. |
| `ostrakon_db_pool_max_conns` | gauge | Configured maximum (`database.max_open_conns`). |
| `ostrakon_db_pool_constructing_conns` | gauge | Connections being opened. |
| `ostrakon_db_pool_acquire_count` | counter | Successful acquires (the name follows the spec, hence no `_total`). |
| `ostrakon_db_pool_empty_acquires_total` | counter | Acquires that had to wait because the pool was empty. Rising: saturation. |
| `ostrakon_db_pool_canceled_acquires_total` | counter | Acquires canceled by their context while waiting. |
| `ostrakon_db_pool_acquire_wait_seconds_total` | counter | Cumulative time spent acquiring connections, waiting included, in seconds (pgx `AcquireDuration`). |
| `ostrakon_db_pool_empty_acquire_wait_seconds_total` | counter | Cumulative wait on an empty pool, in seconds. |

Saturation: `acquired_conns / max_conns` close to 1, or `rate(empty_acquires_total)` > 0.

### Redis

`ostrakon_redis_errors_total{op}` (counter): failed Redis operations. A missing key is not an error. Health-check pings are not counted.

| `op` | Call sites |
|------|------------|
| `rate_limit` | Rate limiter counters (INCR script, MGET). The limiter then degrades to memory. |
| `cache` | API key cache and account denylist (`adapter/storage/redis`). |
| `pubsub` | SSE publish (events, batches, control messages) and the subscriber start. |

There is no `quota` op: the public quota counters live in PostgreSQL, not Redis.

### GeoIP

`ostrakon_geoip_lookups_total{result}` (counter). Not counted when enrichment is disabled.

| `result` | Meaning |
|----------|---------|
| `hit` | The address resolved to a country or a city. |
| `miss` | A valid address with no usable record (private range, unknown address). |
| `error` | Unparseable address, or the database read failed. |

### events_hourly aggregate

`ostrakon_cagg_events_hourly_lag_seconds` (gauge, collector): seconds since the last successful run of the `events_hourly` refresh policy job (`timescaledb_information.job_stats`, computed on the database clock). The policy runs every 15 minutes, so a healthy value stays under about 900. The series is absent (not 0) when there is nothing to measure: the job does not exist, it never succeeded (TimescaleDB reports `-infinity`), or the extension is absent. A failing query keeps the previous value.

## HTTP, ingest, SSE (older metrics)

| Metric | Type | Labels | Meaning |
|--------|------|--------|---------|
| `ostrakon_http_requests_total` | counter | `method`, `path` (route template, or `unmatched`), `status` | Requests. |
| `ostrakon_http_request_duration_seconds` | histogram | `method`, `path` | Request duration. |
| `ostrakon_event_buffer_size` / `ostrakon_event_buffer_capacity` | gauge | none | Ingest buffer fill level and capacity. |
| `ostrakon_events_ingested_total` / `_flushed_total` / `_dropped_total` / `_flush_failed_total` / `_lost_shutdown_total` | counter | none | Ingest accounting. See [Ingest durability](./ingest-durability.md). |
| `ostrakon_sse_active_connections` | gauge | none | SSE streams currently registered on this instance (authenticated and anonymous): +1 on register, -1 on unregister, including account/tenant/trigger revoke closes. An unknown or repeated unregister does not decrement; a registration refused by a limit is not counted. Per instance: sum across instances. |
| `ostrakon_sse_messages_sent_total` | counter | none | Messages placed in a client's send buffer, one per client per message (a broadcast to 3 subscribers adds 3). Counts the hand-off to the stream loop, not the TCP write. Local and Redis-relayed messages alike, once per local client. Per instance. |
| `ostrakon_sse_messages_dropped_total` | counter | none | Messages refused because a client's buffer was full (slow consumer), one per message, not per log warning. Sends to an already closed client and messages withheld from anonymous clients because they cannot be sanitized count as neither. Per instance. |
| `ostrakon_sse_subscriptions` | gauge | none | Current client-trigger subscriptions across open SSE streams, per instance. |
| `ostrakon_sse_subscribed_triggers` | gauge | none | Triggers with at least one SSE subscriber, per instance. |
| `ostrakon_sse_broadcast_panics_total` | counter | none | Panics recovered in the async SSE broadcast that follows an ingest flush. Any increase is a bug worth a look at the logs (the stack is logged); the worker keeps serving. |

## Query cost of the collector

Per cycle: one `GROUP BY` on `accounts`, one on `triggers`, one query of scalar counts (`triggers`, `groups`, `tenants`, `tenant_members`, pending `tenant_invitations` and `trigger_invitations`, `api_keys`, live `refresh_tokens` by `expires_at`), one range read on `events_hourly` (`bucket >= now() - 24h`), and one read of the TimescaleDB job views. Only the last one touches events data, and only through the aggregate: the materialised hours plus the not-yet-materialised tail (about the last hour and a quarter, because the policy keeps `end_offset` at 1 hour), read from raw `events` on its time index. Nothing counts the raw hypertable.
