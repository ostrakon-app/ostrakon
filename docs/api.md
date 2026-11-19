# API Overview

Swagger/OpenAPI docs served at `/swagger/` when the API is running.

`docs/openapi.json` (input of the in-app API reference) is a copy of the swag output, never edited by hand. After changing handler annotations run `make openapi`, then commit `api/docs/` and `docs/openapi.json`. CI (`openapi-check.yml`) fails on drift. The API image runs the same `make swagger` target, so it serves the same spec. Swagger 2.0 has one global `basePath` (`/api/v1`): `/health` is served at the host root, so the in-app reference lists it in `ROOT_PATHS` (`web/src/shared/utils/openApiParser.ts`) to skip the prefix in its curl example.

## Base URL

```
http://localhost:3000/api/v1
```

## Endpoints

### Authentication
- `POST /api/v1/auth/register` — Register new account
- `POST /api/v1/auth/login` — Login
- `POST /api/v1/auth/refresh` — Refresh access token
- `GET /api/v1/auth/me` — Get current account info
- `POST /api/v1/auth/logout` — Logout current session
- `POST /api/v1/auth/logout-all` — Logout all sessions
- `POST /api/v1/auth/rotate` — Rotate credentials

### System
- `GET /api/v1/system/info` — Build identity, environment, migration state, TimescaleDB version (any authenticated account, see [build info](./features/build-info.md))

### API Keys
- `GET /api/v1/keys` — List API keys
- `POST /api/v1/keys` — Create API key
- `DELETE /api/v1/keys/:id` — Revoke API key

### Triggers
- `GET /api/v1/triggers` — List triggers
  - Without `owner`: the caller's personal triggers and those shared with it by grant (unchanged). `owner=personal` / `owner=tenant:<id>` list one workspace (`tags` is ignored).
  - `owner=all`: everything the caller sees, the same set as `scope=all` of `GET /events` (read access instead of stats): personal triggers, triggers of every organization it is a member of (any role, a viewer included) and triggers shared by grant. Third-party public triggers are NOT included. A left organization is absent. API key: an organization's triggers only with `tenant:read:<id>`; grants to the account are not a key's. `tags` applies (a trigger with at least one of them, after the cap). Same response fields as today (`public_quota`, `total_events`), plus `owner_name` (organization name, empty for a personal trigger). Order `(created_at, id)`, capped at 10000: past the cap the list is cut and the response carries the header `X-Truncated: true`. The body stays a JSON array like the other values; a header avoids a wrapper only this value would have. An invalid `owner` is `400`.
- `POST /api/v1/triggers` — Create trigger
- `GET /api/v1/triggers/:id` — Get trigger
- `PATCH /api/v1/triggers/:id` — Update trigger
- `DELETE /api/v1/triggers/:id` — Delete trigger

### Events (nested under triggers)
- `POST /api/v1/triggers/:id/events` — Track single event
- `POST /api/v1/triggers/:id/events/batch` — Track multiple events
  - Optional header `X-Becounted-Client-Id` (8-64 characters `[A-Za-z0-9_-]`), sent by the web app on its authenticated requests, with one random ID per page load (kept in memory, so a duplicated tab gets its own). JWT only: ignored with an API key. Absent or not matching `^[A-Za-z0-9_-]{8,64}$`, it is ignored as if it was not sent (never a `400`, the event is still accepted). It is not stored and is not an idempotency key: it only travels in the SSE `source` (see SSE below).
  - Hitting someone else's public trigger (access from public visibility alone: not owner, not organization member, not grantee) consumes the same per-trigger public quota as the anonymous routes: `429` `quota_exceeded` once full, a batch is truncated to what remains. Owners, members, grantees and their keys are unaffected
- `GET /api/v1/triggers/:id/stats` — Get event statistics
- `GET /api/v1/triggers/:id/events` — List events for a trigger
  - Query: `from`, `to`, `filter`, `sort` (`asc`/`desc`), `limit` (default 100, max 1000), `cursor`
  - Pagination is keyset on `(time, id)`: events sharing a timestamp are neither skipped nor repeated. `next_cursor` (present when `has_more`) is opaque (`<RFC3339Nano>|<id>`): pass it back unchanged as `cursor`. The event `id` itself is not exposed.
  - A bare RFC3339 `cursor` (the former format) is still accepted for one version and behaves as before (strict `time <` / `time >`, so events sharing the cursor instant are skipped). Deprecated: use `next_cursor`.
  - An event inserted after a page was served, with a position the cursor already passed, does not show up in that pagination: restart from the first page to see it.
  - A malformed cursor returns `400`.
- Public triggers of someone else (all per-trigger reads: `/events`, `/events/export`, `/metadata`, `/metadata/facets`, `/stats`, `/geo`): a caller whose access comes only from the trigger being public (not its owner, not a member of its organization, not a grantee) is treated like an anonymous reader. `_`-prefixed metadata keys (`_source_ip`, `_user_agent`, `_geo_*`) are removed from events and CSV rows and from the metadata schema, a facet on such a field returns `400`, and a `filter` on such a key returns `400` (it would confirm a visitor IP). `/geo` and `/stats` stay readable (country/city and count aggregates, like the public routes). Owners, members, grantees and their API keys are unchanged.
- `GET /api/v1/triggers/:id/events/export` — Export events as CSV (streamed, `from`/`to`/`filter` as the list, range capped at 31 days, scope `stats`)
- `GET /api/v1/triggers/:id/metadata` — Get metadata schema for a trigger
- `GET /api/v1/triggers/:id/metadata/facets` — Facets of one metadata field over all the events of the range (scope `stats`, not public)
  - Query: `field` (required, max 128 chars, no control chars), `from` (default `now-1h`), `to`, `filter` (same as `/events`), `limit` (top values, default 5, max 50, `0` skips the top query)
  - Response: `total_events` (events of the range and filter), `present` (events holding the key, so coverage = `present / total_events`), `top` (`[{value, count}]`, scalar string/number/boolean values only, `value` keeps its JSON type), `min`/`max` (only when at least one event holds a number; other types under the key are ignored), effective `from`/`to`
  - The range is clamped to the last 30 days; the two aggregation queries share a 10 s timeout
  - `_`-prefixed (server-injected) keys such as `_geo_country` are accepted only when the trigger's `/metadata` schema exposes them, otherwise `400`
  - Shares the `stats` rate limit with `/events`, `/stats` and `/geo`: `429` when exceeded; clients should fetch facets of expanded fields only
  - A `_`-prefixed field costs one extra schema lookup (1000 events) per call
  - Groups and global scope: no endpoint, call it once per trigger and sum the counts client-side

### Trigger Transfer
- `POST /api/v1/triggers/:id/transfer` — Transfer trigger ownership to another account

### Account
- `GET /api/v1/account/usage` — Get account usage statistics

### Trigger Sharing
- `POST /api/v1/triggers/:id/access` — Grant access to trigger
- `GET /api/v1/triggers/:id/access` — List access grants
- `DELETE /api/v1/triggers/:id/access/:accessId` — Revoke access
- `POST /api/v1/triggers/:id/invitations` — Create invitation
- `GET /api/v1/triggers/:id/invitations` — List invitations
- `DELETE /api/v1/triggers/:id/invitations/:invitationId` — Delete invitation
- `POST /api/v1/invitations/:token/accept` — Accept invitation

### Tenants
- `GET /api/v1/tenants` — List tenants (each carries `role`, the caller's role in it)
- `POST /api/v1/tenants` — Create tenant
- `GET /api/v1/tenants/:id` — Get tenant
- `PATCH /api/v1/tenants/:id` — Update tenant
- `DELETE /api/v1/tenants/:id` — Delete tenant
- `GET /api/v1/tenants/:id/members` — List members
- `PATCH /api/v1/tenants/:id/members/:mid` — Update member role
- `DELETE /api/v1/tenants/:id/members/:mid` — Remove member
- `POST /api/v1/tenants/:id/leave` — Leave tenant
- `GET /api/v1/tenants/:id/invitations` — List tenant invitations
- `POST /api/v1/tenants/:id/invitations` — Create tenant invitation
- `DELETE /api/v1/tenants/:id/invitations/:iid` — Revoke tenant invitation
- `GET /api/v1/tenants/invitations/:token` — Preview invitation (no auth)
- `POST /api/v1/tenants/invitations/:token/accept` — Accept tenant invitation

### Groups
- `GET /api/v1/groups` — List groups
  - Without `owner`: the personal groups (unchanged). `owner=all`: the personal groups plus those of every organization the caller is a member of (any role, like reading a group; API key: needs `tenant:read:<id>`), with `owner_name` for an organization group. Groups have no grants, so none are shared by grant. No cap.
- `POST /api/v1/groups` — Create group
- `GET /api/v1/groups/:id` — Get group
- `PATCH /api/v1/groups/:id` — Update group
- `DELETE /api/v1/groups/:id` — Delete group
- `GET /api/v1/groups/:id/triggers` — List triggers in group
- `GET /api/v1/groups/:id/stats` — Get group statistics
- `GET /api/v1/groups/:id/geo` — Get group geo breakdown (countries + cities, `from`/`to`/`filter`)

### SSE (Server-Sent Events, authenticated)
- `GET /api/v1/events` — List the events of a scope of several triggers, in one global `(time, id)` order (JWT or API key, no route-level scope: `stats` is checked per trigger)
  - Scope: exactly one of `owner`, `scope=all`, `group_id`, `trigger_ids`; none or several is `400`. No scope parameter is never `scope=all`, and an empty value (`owner=`) is `400`.
    - `owner=personal` or `owner=tenant:<id>`: the triggers owned by that workspace, like `GET /triggers?owner=`. Triggers shared with the caller by grant are NOT included (use `scope=all` or `trigger_ids`). A tenant needs membership (any role, a viewer included).
    - `scope=all`: everything the caller sees: personal, organizations the caller belongs to, triggers shared by grant.
    - `group_id=<id>`: the triggers of the group (personal group, or group of an organization the caller belongs to).
    - `trigger_ids=a,b,c`: explicit list, at most 50.
  - Query: `from` (default `now-1h`), `to`, `filter` (same JSON as `/triggers/:id/events`), `sort`, `limit` (default 100, max 200), `cursor` (same `next_cursor` as the per-trigger endpoint, legacy bare timestamp accepted)
  - Window: at most 30 days. A `from` older than `to - 30d` is clamped (no error), like facets and geo.
  - Response: `events` (each with its `trigger_id`), `next_cursor`, `has_more`, `skipped_trigger_ids`, `truncated`
  - Triggers the caller may not read (`stats`) are left out. With `trigger_ids` they come back in `skipped_trigger_ids`; a nonexistent id and a denied one are not told apart. Other scopes leave it empty. A group, or an `owner=tenant:` workspace, the caller cannot see (missing included) is `404`.
  - API key: needs `trigger:stats` on each trigger (a key limited to one trigger reads that trigger), and `tenant:read:<id>` for `owner=tenant:<id>` and for each organization trigger inside `scope=all`, `group_id` and `trigger_ids` (without it the trigger is skipped; for `owner`/`group_id` the whole scope is `404`).
  - The `tenant:read:<id>` requirement for API keys is stricter than `GET /triggers/:id/events` (which checks `trigger:stats` on the trigger only). Kept on purpose: a key reaches an organization's data here only with an explicit tenant scope.
  - Public triggers of someone else: a caller who reads a trigger only because it is public (not its owner, not a member of its organization, not a grantee) gets its events without the server-generated metadata keys (`_source_ip`, `_user_agent`, `_geo_*`), like an anonymous reader. Owners, members and grantees still see them. Mixed scopes strip per trigger. A `filter` on a `_`-prefixed key is refused with `400` for the whole call as soon as the scope holds one such trigger (it would confirm a visitor's IP or location).
  - Window and cursor: `from`/`to` may be relative (`now-1h`) and are recomputed on each page. With a `cursor`, the cursor is the start of the window (lower bound with `sort=asc`, upper bound with `sort=desc`), so a recomputed relative bound never drops events. Same for `GET /triggers/:id/events`. On this endpoint the cursor is clamped into the window: an ascending cursor older than `to - 30d` is brought back to it, a descending one newer than `to` is brought back to `to` (same result as a request without cursor, no `400`). `GET /triggers/:id/events` has no lookback cap, so nothing to clamp there.
  - Cap, applied after the access filter: 10000 triggers for `scope=all`, 500 for `owner` and `group_id`. Beyond it the response sets `truncated: true` (never a `400`) and covers the oldest triggers by `(created_at, id)`: the set is the same from one call to the next, so pagination stays valid. Triggers created later sort last and are the ones left out.
  - At most 4 concurrent listings per account and instance (`429`), each bounded to 10 s (`503`). Shares the `stats` rate limit.
  - Query shape: up to 16 triggers use one index probe per trigger merged globally; more use `trigger_id = ANY` (see `docs/features/events-id-cursor.md`).
- `GET /api/v1/stats` — Time buckets of the triggers of a scope, one entry per trigger (JWT or API key, no route-level scope: `stats` is checked per trigger). Built for list sparklines.
  - Scope: exactly one of `owner`, `scope=all`, `group_id`, `trigger_ids` (50 max), with the same resolver, `404`/`400`/`401` rules, `skipped_trigger_ids`, `truncated` (10000 for `scope=all`, 500 otherwise, after access filtering, oldest triggers kept) and API key rules (`trigger:stats` per trigger, `tenant:read:<id>` for an organization's triggers) as `GET /events`.
  - `by=trigger` is required: without it `400` (no global aggregate here, `GET /groups/:id/stats` stays for a group total).
  - Query: `interval` (default `1m`, same values as the per-trigger endpoint, else `400`), `from` (default `now-1h`), `to`, `filter` (same JSON as `/triggers/:id/stats`).
  - Response: `{"triggers": {"<id>": {"buckets": [{"time", "count"}]}}, "skipped_trigger_ids": [], "truncated": false}`. Buckets are exactly those of `GET /triggers/:id/stats` for the same `interval`/`from`/`to`/`filter`: `time_bucket` alignment, bounds inclusive, only the buckets that hold events, at most 10000 per trigger (the first ones). A readable trigger without events has `buckets: []`; a skipped trigger has no entry and is listed in `skipped_trigger_ids`.
  - Window clamped to the last 30 days (a wider `from` is brought back to `to - 30 days`; the per-trigger endpoint has no clamp). More than 200000 buckets over all the triggers: `400` (widen the `interval` or narrow the window).
  - A `filter` on a `_`-prefixed key is refused (`400`) for the whole call as soon as the scope holds a public trigger of someone else read through its visibility alone (same rule as `GET /events`).
  - One grouped SQL pass (`GROUP BY trigger_id, bucket` on `trigger_id = ANY`), a constant number of statements whatever the size of the scope (resolution included). At most 4 concurrent calls per account and instance (`429`), each bounded to 10 s (`503`). Shares the `stats` rate limit.
- `GET /api/v1/events/schema` and `GET /api/v1/events/facets` — Metadata schema and field facets merged over a scope (JWT or API key, no route-level scope: `stats` is checked per trigger). Per-trigger endpoints (`/triggers/:id/metadata`, `/triggers/:id/metadata/facets`) are unchanged.
  - Scope, `404`/`400`/`401`, `skipped_trigger_ids`, `truncated` (10000 for `scope=all`, 500 otherwise, oldest triggers kept, never a `400`), API key rules (`trigger:stats` per trigger, `tenant:read:<id>` for an organization's triggers), at most 4 concurrent calls per account and instance (`429`, schema and facets share the slot), 10 s per call (`503`), `stats` rate limit: exactly those of `GET /events` and `GET /stats`. Nothing readable: empty result, no query.
  - `GET /events/schema?<scope>` returns `{"fields": {"<key>": "<type>"}, "total_events_analyzed": n, "skipped_trigger_ids": [], "truncated": false}`.
    - Sample: per trigger, the 1000 most recent events of the last 30 days (the per-trigger endpoint samples the same 1000 most recent events, with no window). One index probe per trigger, so a chatty trigger never crowds out a quiet one. `fields` is the union over the scope.
    - Type conflicts: one rule everywhere, the smallest type in alphabetical order (`array` < `boolean` < `null` < `number` < `object` < `string`). It is the rule the per-trigger endpoint applies to a key seen with several types in one trigger, and it is applied across triggers too. Deterministic, not a majority vote.
    - `total_events_analyzed` is the number of events sampled (at most 1000 per trigger), NOT the all-time event count the per-trigger endpoint returns under the same name.
  - `GET /events/facets?<scope>&field&from&to&filter&limit` returns `{"field", "from", "to", "total_events", "present", "top": [{"value", "count"}], "min", "max", "skipped_trigger_ids", "truncated"}`. Same semantics as `/triggers/:id/metadata/facets`: `field` required (max 128 characters), `limit` default 5, capped at 50, `0` skips the top values, `from` default `now-1h`, window clamped to the last 30 days (`to` before `from`: `400`), `min`/`max` only for JSON numbers, only scalar values in `top`, `"1"` and `1` kept apart.
    - Exact counts: `COUNT(*) ... WHERE trigger_id = ANY(...)`, then `GROUP BY value` over the whole scope, then the top N. It is not a merge of per-trigger top values (a value second in every trigger can be first overall). `total_events`, `present` and each `count` equal the sum of the per-trigger endpoints' results; `min`/`max` the min/max of theirs.
    - A server-generated field (`_*`) is facetable only when the merged schema exposes it, like on one trigger (`400` otherwise).
  - Public triggers of someone else: when the scope holds one trigger read through its public visibility alone (`ResolvedScope.PublicOnly`), the whole call reads like an anonymous visitor. Schema: every `_*` field is dropped from the merged schema (also those of the caller's own triggers in the same scope: the merged schema does not say which trigger a field came from). Facets: a `_*` `field` is `400` (`invalid field`) and a `filter` on a `_*` key is `400`, as for `GET /events` and `GET /stats`.
  - SQL: the schema is one statement (`unnest(ids)` + `LATERAL ... ORDER BY time DESC LIMIT 1000`, then `DISTINCT ON (key)`); facets are two (summary, top values) over `trigger_id = ANY`. A call costs a constant number of statements whatever the scope (resolution included, at most 7). Measured on 1M events / 10000 triggers (BEC-207 bench, warm cache, 30-day window): schema 194 ms at 50 triggers, 384 ms at 500, 3.7 s at 10000 (`scope=all`); facets over 30 days 175-250 ms at 50 and 500 triggers, 0.4-1.0 s at 10000. Worst case for the schema at 10000 dense triggers (10M sampled rows) was not measured and may hit the 10 s limit (`503`).
- `GET /api/v1/events/stream` — Stream all events
- `GET /api/v1/events/stream/:id` — Stream events for specific trigger
  - Emitter tab: for an event ingested with a JWT and a valid `X-Becounted-Client-Id`, the authenticated `source` of the `event` and `batch_event` messages carries `client_id`. A web tab skips an event only when `source.auth_type` is `jwt` and `source.client_id` is its own ID (it already counted it optimistically); another tab or device of the same account counts it. An event without `client_id` (API key, SDK, old client) is counted by every tab. Ingestion batches of one flush are split per tab, so a batch mixing two tabs yields one `batch_event` per tab. `client_id` is never sent to anonymous readers nor to readers whose access comes from the trigger's public visibility alone (their `source` stays a plain `public` one).
  - A reader whose access comes from the trigger's public visibility alone gets the anonymous payload (no `_source_ip`, `_user_agent`, `_geo_*`, emitter). It fails closed: only a positive owner/member/grantee access gets the raw payload. Revoking an access grant re-evaluates the open streams of the trigger on every instance: the revoked account drops the trigger (private) or switches to the anonymous payload (public).

### Public Endpoints (no auth, IP rate-limited)
- `GET /api/v1/public/triggers` — List public triggers
- `GET /api/v1/public/triggers/:id` — Get public trigger
- `GET /api/v1/public/triggers/:id/stats` — Get public trigger stats
- `GET /api/v1/public/stats` — Time buckets of several public triggers, by trigger (list sparklines of a public page)
  - Query: `trigger_ids` (required, 50 max), `interval`, `from`, `to`, `filter` (defaults and values as `GET /api/v1/stats`; `_`-prefixed filter keys are refused with `400`, even when no id is public). `by` is not needed (always by trigger); `owner`, `scope`, `group_id` are `400`.
  - Only triggers with `visibility=public` are read. Every other id, private or nonexistent, is listed in `skipped_trigger_ids` and nothing tells the two apart. Same response shape and window clamp as `GET /api/v1/stats`; `truncated` is always `false`.
  - One grouped SQL pass, two statements per call whatever the number of ids, bounded to 10 s (`503`). Shares the public `stats` rate limit (per IP). At most 2 calls per client IP and 16 in total run at once per API instance; beyond that `429` (`too_many_requests`).
- `GET /api/v1/public/triggers/:id/events` — List public trigger events
- `GET /api/v1/public/triggers/:id/metadata` — Get public trigger metadata schema
- `POST /api/v1/public/triggers/:id/events` — Track event on public trigger
- `POST /api/v1/public/triggers/:id/events/batch` — Track batch events on public trigger
- `GET /api/v1/public/trigger/:slug` — Get public trigger by slug
- `POST /api/v1/public/trigger/:slug` — Track event on public trigger by slug
- `POST /api/v1/public/trigger/:slug/batch` — Track batch events on public trigger by slug
- `GET /api/v1/public/events/stream/:id` — Stream public trigger events
- `GET /api/v1/public/events/stream/trigger/:slug` — Stream public trigger events by slug

### System
- `GET /health` — Health check
- `GET /metrics` — Prometheus metrics (optionally auth-protected)
- `GET /swagger/*` — Swagger UI documentation

## Auth details

See `docs/auth.md` for full specification: OSP flow, JWT structure, API key scopes, rate limiting.
