# API Overview

Swagger/OpenAPI docs served at `/swagger/` when the API is running.

`docs/openapi.json` (input of the in-app API reference) is a copy of the swag output, never edited by hand. After changing handler annotations run `make openapi`, then commit `api/docs/` and `docs/openapi.json`. CI (`openapi-check.yml`) fails on drift. The API image runs the same `make swagger` target, so it serves the same spec. Swagger 2.0 has one global `basePath` (`/api/v1`): `/health` is served at the host root, so the in-app reference lists it in `ROOT_PATHS` (`web/src/shared/utils/openApiParser.ts`) to skip the prefix in its curl example.

## Base URL

```
http://localhost:3000/api/v1
```

Every example in the user guides (https://docs.ostrakon.dev) uses the placeholder host below: replace it with the host of your instance.

```
https://ostrakon.example.com/api/v1
```

There is no hosted instance: the base URL is the address of your own deployment.

## Endpoints

Every route registered in `api/internal/adapter/api/router.go` is listed below (89 under `/api/v1`, plus `/health`, `/metrics` and `/swagger/*` at the host root). `docs/openapi.json` is the machine-readable index of the same routes. Auth and scope per route family are summarised in the "Auth by route" section below.

### Authentication
- `POST /api/v1/auth/register` — Register new account
- `POST /api/v1/auth/login` — Login
- `POST /api/v1/auth/refresh` — Refresh access token
- `GET /api/v1/auth/oidc/:id/cli/start` — Start an SSO login for the `ostra` CLI (loopback redirect, PKCE S256), see [Authentication: CLI login](./auth.md#cli-login-loopback)
- `POST /api/v1/auth/oidc/cli/confirm/lookup` and `POST /api/v1/auth/oidc/cli/confirm` — Confirmation step of that flow, done in the browser that ran the provider login (cookie, no JWT): describe the pending request, then approve or cancel it and get the loopback URL to go to
- `POST /api/v1/auth/cli/token` — Trade the one-time code of that flow for a session (same body as login)
- `GET /api/v1/auth/me` — Get current account info
- `PATCH /api/v1/auth/me` — Set or clear the display name. Body `{"display_name": "Alice"}`, `""` clears it, absent or `null` is refused with `400`; at most 20 characters (letters, digits, space, `-`, `_`, `.`), trimmed, not unique (JWT only)
- `POST /api/v1/auth/logout` — Logout current session
- `POST /api/v1/auth/logout-all` — Logout all sessions
- `POST /api/v1/auth/password`: Change the account password (JWT only, revokes all refresh tokens)
- `DELETE /api/v1/auth/account`: Delete the account and all its data. Body `{"password": "..."}` confirms (or `{"confirm_username": "..."}` for passwordless accounts); `202`, access is cut at once and erasure continues in the background (JWT only, irreversible, `409` while the account owns a shared tenant)
- `GET /api/v1/auth/sessions` — List the active sessions (JWT only)
- `DELETE /api/v1/auth/sessions/:id` — Revoke a session and its refresh token (JWT only)
- `GET /api/v1/auth/login-history` — Authentication events of the account, newest first (JWT only)
- `POST /api/v1/auth/device/code`, `POST /api/v1/auth/device/token`: CLI login by device code, see [Authentication: CLI login](./auth.md#cli-login-device-code) (`404 device_flow_disabled` without Redis or `redirect_base_url`)
- `POST /api/v1/auth/device/lookup`, `/approve`, `/deny`: Show, approve or deny a pending device login by `user_code` (JWT only, approve and deny also need the refresh cookie of the token session)

### System
- `GET /api/v1/system/info` — `version`, `edition` (`community` or `saas`) and `plans_enabled` for any authenticated account; commit, build date, environment, migration state and TimescaleDB version for instance admins only (see [build info](./features/build-info.md) and [editions](./features/editions.md))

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
  - A caller who reads the trigger only because it is public (not its owner, not a member of its organization, not a grantee) gets no `account_id`, `owner_id`, `group_id` nor `public_quota`, like an anonymous visitor. The fields are absent, the rest of the response is the same. They are also absent when the caller's rights cannot be looked up.
- `PATCH /api/v1/triggers/:id` — Update trigger
  - A trigger `slug` is unique across the whole instance, private triggers included: `POST /api/v1/triggers` and this route answer `409` `slug_exists` for a slug that is already taken, without saying by whom.
- `DELETE /api/v1/triggers/:id` — Delete trigger

### Events (nested under triggers)
- `POST /api/v1/triggers/:id/events` — Track single event
- `POST /api/v1/triggers/:id/events/batch` — Track multiple events
  - Optional header `X-Ostrakon-Client-Id` (8-64 characters `[A-Za-z0-9_-]`), sent by the web app on its authenticated requests, with one random ID per page load (kept in memory, so a duplicated tab gets its own). JWT only: ignored with an API key. Absent or not matching `^[A-Za-z0-9_-]{8,64}$`, it is ignored as if it was not sent (never a `400`, the event is still accepted). It is not stored and is not an idempotency key: it only travels in the SSE `source` (see SSE below).
  - Hitting someone else's public trigger (access from public visibility alone: not owner, not organization member, not grantee) consumes the same per-trigger public quota as the anonymous routes: `429` `quota_exceeded` once full, a batch is truncated to what remains. Owners, members, grantees and their keys are unaffected
- `GET /api/v1/triggers/:id/stats` — Get event statistics
  - The query is bounded by `stats.timeout` (default 10 s, see configuration): past it `503` `{"error": "stats_timeout", "message": "stats request timed out, narrow the window or the scope"}`. Same for `GET /groups/:id/stats` and `GET /public/triggers/:id/stats`.
  - Query: `from`, `to`, `interval`, `filter`, `measure` (BEC-312, see "Measure" below)
- Public-only window: a caller who reads a trigger only because it is public (not its owner, not a member of its organization, not a grantee with `stats`), JWT or API key, reads its events like an anonymous visitor, the last 30 days before now. `GET /triggers/:id/events` moves an older `from` (and an older `sort=asc` cursor) to that bound, returns an empty list for a window that ends before it and `400` for an unreadable range; `GET /triggers/:id/events/export` does the same and exports the header alone for an empty window (its 31 day limit applies to the requested range); `GET /events` bounds those triggers only, the others of the call keep the whole window (when every trigger of the call is bounded, `from` itself is moved, and a window ending before the bound is an empty list). The facets (`/triggers/:id/metadata/facets`, `/events/facets`) and `/events/breakdown` apply the same bound the same way: an older `from` only counts the events of the last 30 days, a window that ends before the bound is an empty result, not an error. When the scope also holds triggers that are not bounded, a `from` at most one minute older than the bound counts as inside it. An API key of an account holding a `stats` grant on the trigger is not limited on the multi-trigger routes either. The same applies when the rights lookup fails. Its `/triggers/:id/metadata` and `/events/schema` (as soon as the scope holds one such trigger) carry no `field_stats`. `stats` and `geo` are not bounded in age.
- `GET /api/v1/triggers/:id/events` — List events for a trigger
  - Query: `from`, `to`, `filter`, `sort` (`asc`/`desc`), `limit` (default 100, max 1000), `cursor`
  - Pagination is keyset on `(time, id)`: events sharing a timestamp are neither skipped nor repeated. `next_cursor` (present when `has_more`) is opaque (`<RFC3339Nano>|<id>`): pass it back unchanged as `cursor`. The event `id` itself is not exposed.
  - A bare RFC3339 `cursor` (the former format) is still accepted for one version and behaves as before (strict `time <` / `time >`, so events sharing the cursor instant are skipped). Deprecated: use `next_cursor`.
  - An event inserted after a page was served, with a position the cursor already passed, does not show up in that pagination: restart from the first page to see it.
  - A malformed cursor returns `400`.
- Public triggers of someone else (all per-trigger reads: `/events`, `/events/export`, `/metadata`, `/metadata/facets`, `/stats`, `/geo`): a caller whose access comes only from the trigger being public (not its owner, not a member of its organization, not a grantee) is treated like an anonymous reader. `_`-prefixed metadata keys (`_source_ip`, `_user_agent`, `_geo_*`) are removed from events and CSV rows and from the metadata schema, a facet on such a field returns `400`, and a `filter` on such a key returns `400` (it would confirm a visitor IP). `/geo` and `/stats` stay readable (country/city and count aggregates, like the public routes). Owners, members, grantees and their API keys are unchanged.
- `GET /api/v1/triggers/:id/events/export` — Export events as CSV (streamed, `from`/`to`/`filter` as the list, range capped at 31 days, scope `stats`)
- `GET /api/v1/triggers/:id/metadata`: Get metadata schema for a trigger: `{"trigger_id", "fields": {"<key>": "<type>"}, "field_stats": {"<key>": {"present": n, "distinct": n, "distinct_capped": false}}, "total_events_analyzed": n}`. `field_stats` (BEC-367) is the one of `GET /events/schema` (same SQL, one trigger): over the 1000 most recent events sampled for the types (no window), `present` and `distinct` (capped at 1000, `distinct_capped: true`); A public-only reader gets no `field_stats` at all (like the public route) and no `_*` key in `fields`. Additive.
- `GET /api/v1/triggers/:id/geo` — Event counts per country and city (scope `stats`; query `from`, `to`, `filter`)
- `GET /api/v1/triggers/:id/metadata/facets` — Facets of one metadata field over all the events of the range (scope `stats`, not public)
  - Query: `field` (required, max 128 chars, no control chars), `from` (default `now-1h`), `to`, `filter` (same as `/events`), `limit` (top values, default 5, max 50, `0` skips the top query)
  - Response: `total_events` (events of the range and filter), `present` (events holding the key, so coverage = `present / total_events`), `top` (`[{value, count}]`, scalar string/number/boolean values only, `value` keeps its JSON type), `min`/`max` (only when at least one event holds a number; other types under the key are ignored), effective `from`/`to`
  - The range is clamped to the last 30 days; the two aggregation queries share a 10 s timeout
  - `_`-prefixed (server-injected) keys such as `_geo_country` are accepted only when the trigger's `/metadata` schema exposes them, otherwise `400`
  - Shares the `stats` rate limit with `/events`, `/stats` and `/geo`: `429` when exceeded; clients should fetch facets of expanded fields only
  - A `_`-prefixed field costs one extra schema lookup (1000 events) per call
  - Groups and global scope: no endpoint, call it once per trigger and sum the counts client-side

### Trigger Transfer
- `POST /api/v1/triggers/:id/transfer` — Move a trigger between a personal account and a tenant (JWT only, no API key). Body `{"target_type": "tenant" | "account", "target_id": "<uuid>"}`.
  - `target_type: "tenant"`: the caller must own the trigger personally and be owner or admin of the tenant.
  - `target_type: "account"`: the trigger must belong to a tenant, the caller must be owner or admin of it, and `target_id` is the receiving account. A personal trigger cannot be handed to another account directly (`403`).
  - The trigger becomes private (`allow_public_events` off) and leaves its group.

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
- `GET /api/v1/tenants/:id/members` — List members (each carries `display_name` when the account set one; members of the tenant only)
- `PATCH /api/v1/tenants/:id/members/:mid` — Update member role
- `DELETE /api/v1/tenants/:id/members/:mid` — Remove member
- `POST /api/v1/tenants/:id/leave` — Leave tenant
- `GET /api/v1/tenants/:id/invitations` — List tenant invitations
- `POST /api/v1/tenants/:id/invitations` — Create tenant invitation
- `DELETE /api/v1/tenants/:id/invitations/:iid` — Revoke tenant invitation
- `GET /api/v1/tenants/invitations/:token` — Preview invitation (needs a logged-in account, JWT or API key; carries `inviter_display_name` when the inviter set one)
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

### Panes (Explore panels, JWT only)
- `GET /api/v1/panes` — List the account's panes, most recently updated first
- `POST /api/v1/panes` — Create a pane on a trigger or group the account can access
- `PATCH /api/v1/panes/:id`: Update a pane (name, config, width `half`/`full`, `public`)
  - `public: true` shows the pane to the anonymous visitors of its trigger (see `GET /api/v1/public/triggers/:id/panes`). Opt-in per pane, `false` by default. It publishes the pane name and its whole config, filter values included (`GET /api/v1/public/triggers/:id/panes` returns them as stored). Only a pane of a trigger works (`400` for a group pane), and the account needs the manage right on that trigger (`403` otherwise). Refused with `400` when the axis, the cross axis, a filter key or the measure key starts with `_` (server-generated metadata), `@country` included; the check covers every pane type, and a `map` pane follows the same rules and may also use `@country` as its axis (its data comes from `GET /api/v1/public/triggers/:id/geo`). The same config rule applies to a config change on a pane already public, which also needs the manage right on the trigger on every change, name and width included (`403` for an owner who lost it, who can still send `public: false`). `public: false` is always accepted from the owner. Takedown: an account that does not own the pane but has the manage right on its trigger can send `public: false`, as the only field, to a public pane of that trigger, which becomes private (usual `200` response); a field sent as `null` counts as absent; every other request on the pane of another account is `404`. The ids come from `GET /api/v1/public/triggers/:id/panes`, which lists public panes of any account but omits those whose owner no longer has the manage right, and answers `404` when the trigger is private. The pane response carries `public`.
- `DELETE /api/v1/panes/:id` — Delete a pane
- `GET /api/v1/triggers/:id/panes`: Panes of a trigger (the first call of an account with the manage right on the trigger also creates its default panes, once; any other reader gets only the panes it already has, possibly none. Same rule for groups)
- `PUT /api/v1/triggers/:id/panes/order` — Set the display order of a trigger's panes
- `GET /api/v1/groups/:id/panes` — Panes of a group
- `PUT /api/v1/groups/:id/panes/order` — Set the display order of a group's panes

### Scoped reads and SSE (authenticated)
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
  - Window and cursor: `from`/`to` may be relative (`now-1h`) and are recomputed on each page. With a `cursor`, the cursor is the start of the window (lower bound with `sort=asc`, upper bound with `sort=desc`), so a recomputed relative bound never drops events. Same for `GET /triggers/:id/events`. On this endpoint the cursor is clamped into the window: an ascending cursor older than `to - 30d` is brought back to it, a descending one newer than `to` is brought back to `to` (same result as a request without cursor, no `400`). `GET /triggers/:id/events` has no lookback cap, so nothing to clamp there, except for a public-only reader (see the public-only window below).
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
- `GET /api/v1/events/schema` and `GET /api/v1/events/facets` — Metadata schema and field facets merged over a scope (JWT or API key, no route-level scope: `stats` is checked per trigger). `/triggers/:id/metadata` returns the same `field_stats` for one trigger; `/triggers/:id/metadata/facets` is unchanged.
  - Scope, `404`/`400`/`401`, `skipped_trigger_ids`, `truncated` (10000 for `scope=all`, 500 otherwise, oldest triggers kept, never a `400`), API key rules (`trigger:stats` per trigger, `tenant:read:<id>` for an organization's triggers), at most 4 concurrent calls per account and instance (`429`, schema and facets share the slot), 10 s per call (`503`), `stats` rate limit: exactly those of `GET /events` and `GET /stats`. Nothing readable: empty result, no query.
  - `GET /events/schema?<scope>` returns `{"fields": {"<key>": "<type>"}, "field_stats": {"<key>": {"present": n, "distinct": n, "distinct_capped": false}}, "total_events_analyzed": n, "skipped_trigger_ids": [], "truncated": false}`.
    - Sample: per trigger, the 1000 most recent events of the last 30 days (the per-trigger endpoint samples the same 1000 most recent events, with no window). One index probe per trigger, so a chatty trigger never crowds out a quiet one. `fields` is the union over the scope.
    - Type conflicts: one rule everywhere, the smallest type in alphabetical order (`array` < `boolean` < `null` < `number` < `object` < `string`). It is the rule the per-trigger endpoint applies to a key seen with several types in one trigger, and it is applied across triggers too. Deterministic, not a majority vote.
    - `field_stats` gives, per key of `fields` and over the same sampled events, `present` (events holding the key) and `distinct` (distinct JSON values, `1` and `"1"` kept apart), capped at 1000 with `distinct_capped: true` (`distinct` is then 1000). Read by the same single query as the types. `field_stats` is absent, and server `_*` keys are hidden from `fields`, when the scope holds a trigger read only because it is public (an API key of an account holding a `stats` grant on it keeps `field_stats`). No `from`/`to`: the window is the sample.
    - `total_events_analyzed` is the number of events sampled (at most 1000 per trigger), NOT the all-time event count the per-trigger endpoint returns under the same name.
  - `GET /events/facets?<scope>&field&from&to&filter&limit` returns `{"field", "from", "to", "total_events", "present", "top": [{"value", "count"}], "min", "max", "skipped_trigger_ids", "truncated"}`. Same semantics as `/triggers/:id/metadata/facets`: `field` required (max 128 characters), `limit` default 5, capped at 50, `0` skips the top values, `from` default `now-1h`, window clamped to the last 30 days (`to` before `from`: `400`), `min`/`max` only for JSON numbers, only scalar values in `top`, `"1"` and `1` kept apart.
    - Exact counts: `COUNT(*) ... WHERE trigger_id = ANY(...)`, then `GROUP BY value` over the whole scope, then the top N. It is not a merge of per-trigger top values (a value second in every trigger can be first overall). `total_events`, `present` and each `count` equal the sum of the per-trigger endpoints' results; `min`/`max` the min/max of theirs.
    - A server-generated field (`_*`) is facetable only when the merged schema exposes it, like on one trigger (`400` otherwise).
  - Public triggers of someone else: when the scope holds one trigger read through its public visibility alone (`ResolvedScope.PublicOnly`), the whole call reads like an anonymous visitor. Schema: every `_*` field is dropped from the merged schema (also those of the caller's own triggers in the same scope: the merged schema does not say which trigger a field came from). `field_stats` is absent, for the same reason. Facets: a `_*` `field` is `400` (`invalid field`) and a `filter` on a `_*` key is `400`, as for `GET /events` and `GET /stats`.
  - SQL: the schema is one statement (`unnest(ids)` + `LATERAL ... ORDER BY time DESC LIMIT 1000`, then `DISTINCT ON (key)`); facets are two (summary, top values) over `trigger_id = ANY`. A call costs a constant number of statements whatever the scope (resolution included, at most 7). Measured on 1M events / 10000 triggers (BEC-207 bench, warm cache, 30-day window): schema 194 ms at 50 triggers, 384 ms at 500, 3.7 s at 10000 (`scope=all`); facets over 30 days 175-250 ms at 50 and 500 triggers, 0.4-1.0 s at 10000. Worst case for the schema at 10000 dense triggers (10M sampled rows) was not measured and may hit the 10 s limit (`503`).
- `GET /api/v1/events/breakdown` — Exact breakdown of the events of a scope by one axis (`dimension`: `hour`, `weekday`, `@country` or a metadata key) or by a pair of axes (`cross`); `tz` (IANA, default UTC), `from`, `to`, `filter`, `limit` (default 20, max 50). Same scope parameters, access rules and limits as `GET /events` (see `docs/features/pane-breakdown.md`). `measure` (default `count`, or `sum:<metadata key>`) sums a numeric key per value instead of counting events (see "Measure" below).
  - Measure (BEC-312): `measure=count` (default, or absent) counts events. `measure=sum:<key>` sums the numeric metadata key per time bucket on `GET /triggers/:id/stats` and per value (or per pair with `cross`) on `GET /events/breakdown`. It always reads raw events (never the `events_hourly` rollup) bounded by the window and the trigger ids. Sums are clamped to +-1e308 (a larger sum reads as 1e308, never an error), and `total_value` is computed in SQL. Only events whose value under `<key>` is a JSON number are summed: a missing key, a string (`"1.5"`), `null`, a boolean or an object is ignored, neither an error nor counted. Values are ranked by descending sum.
  - Response with a sum: each bucket (and breakdown pair) gains `value` (the sum), `count` stays the number of events summed, the response gains `total_value` (the sum behind `total`) and `measure` (`sum:<key>`; the breakdown always echoes `count` or `sum:<key>`). Without a sum none of `value` and `total_value` is present, the figures are unchanged.
  - Validation: any `measure` other than `count` or `sum:<key>` is `400`, with `{"error": "invalid_request", "message": "invalid measure, expected count or sum:<metadata key>"}`. The key follows the facet field rules: non-empty, 128 characters max, valid UTF-8, no control character. It is bound as a SQL parameter, never concatenated. On a public trigger of someone else (breakdown and stats), a `_` key is `400` like a facet. Group stats (`GET /groups/:id/stats`), `GET /stats` and the public stats routes do not take `measure`.
  - Example: cost per ticket over 7 days, on the trigger `cc-turn-end` (`ticket` and `team_session` are metadata keys): `GET /events/breakdown?trigger_ids=<id>&dimension=ticket&measure=sum:cost_usd&from=now-168h`, then `dimension=team_session` for the sessions.
  - Pane config: `config.measure` (`count`, `sum:<key>` or absent) is stored with the pane and validated like the query parameter (`400` otherwise); a `map` pane with a sum is `400` too (the map only counts).
  - Cost (BEC-312, TimescaleDB 2.24 / PG 16, 2M events over 14 days of which 1M on the read trigger, 3 chunks, 7-day window, warm cache): sum per `ticket` (300 values) 296 ms, per `team_session` (3000 values) 424 ms, over the 14 days 880 ms; stats per hour 137 ms. One statement, time and `trigger_id` predicates (chunk exclusion plus `idx_events_trigger_time_id`), no extra connection.
- `GET /api/v1/events/stream` — Stream all events (scope `trigger:stats:*`)
- `GET /api/v1/events/stream/:id` — Stream events for specific trigger (scope `trigger:stats:<id>`)
  - Wire format: named SSE messages `connected` (`{type, client_id, subscriptions}`), `event` (payload `type` is `batch_event` — `id`, `trigger_id`, `event_count`, `event_time`, `source` — or `event`, one event with its `metadata`) and `heartbeat` (`{type, timestamp}`, every 30 s by default). There is no `stats` message. A browser `EventSource` must use `addEventListener` with these names: `onmessage` only receives unnamed messages, so it never fires.
  - Per-event mode: `?mode=events` (both endpoints; default and `mode=batch` keep the aggregated stream; any other value is `400`). The stream then carries one `event` message per event instead of `batch_event` ones: `id:` line (the event message id), payload `{id, type: "event", trigger_id, event_time, metadata, source}`. Batch clients never get these messages and per-event clients never get `batch_event`. Same auth, scopes and sanitization as above (a public-only reader gets the anonymous payload). Only the authenticated endpoints have it; public streams stay aggregated.
  - Per-event backpressure: each per-event connection is capped at `sse.event_stream_max_rate` events per second (default 100, token bucket). Above the cap events are dropped, never queued, and the next frames carry a `dropped` message (`event: dropped`, `{type: "dropped", dropped: <n>}`, also on heartbeat ticks). A connection that stays over the cap for 30 s is closed (the client reconnects). A full client buffer (`sse.client_buffer_size`) drops and counts the same way.
  - Per-event fan-out is interest-gated: an instance subscribes to the Redis channel `sse:rawevents:trigger:<id>` only while it has a per-event client on that trigger, and the publisher publishes individual events only for triggers whose channel has a subscriber (one `PUBSUB NUMSUB` per flush). Nothing is serialized or published for a trigger nobody follows per event. A client that connects right after the check misses the events of that flush, as a live `tail -f` does.
  - Last-Event-ID is not supported: the `id:` is the ephemeral message id, events are not stored by the stream and a reconnect with `Last-Event-ID` is ignored. Events emitted while disconnected are not replayed.
  - Authenticate with a header (`Authorization: Bearer` or `X-API-Key`), which a native `EventSource` cannot send.
  - Emitter tab: for an event ingested with a JWT and a valid `X-Ostrakon-Client-Id`, the authenticated `source` of the `event` and `batch_event` messages carries `client_id`. A web tab skips an event only when `source.auth_type` is `jwt` and `source.client_id` is its own ID (it already counted it optimistically); another tab or device of the same account counts it. An event without `client_id` (API key, SDK, old client) is counted by every tab. Ingestion batches of one flush are split per tab, so a batch mixing two tabs yields one `batch_event` per tab. `client_id` is never sent to anonymous readers nor to readers whose access comes from the trigger's public visibility alone (their `source` stays a plain `public` one).
  - A reader whose access comes from the trigger's public visibility alone gets the anonymous payload (no `_source_ip`, `_user_agent`, `_geo_*`, emitter). It fails closed: only a positive owner/member/grantee access gets the raw payload. Revoking an access grant re-evaluates the open streams of the trigger on every instance: the revoked account drops the trigger (private) or switches to the anonymous payload (public).

### Public Endpoints (no auth, IP rate-limited)
- `GET /api/v1/public/triggers` — List public triggers
- `GET /api/v1/public/triggers/:id` — Get public trigger
- `GET /api/v1/public/triggers/:id/stats` — Get public trigger stats
- `GET /api/v1/public/stats` — Time buckets of several public triggers, by trigger (list sparklines of a public page)
  - Query: `trigger_ids` (required, 50 max), `interval`, `from`, `to`, `filter` (defaults and values as `GET /api/v1/stats`; `_`-prefixed filter keys are refused with `400`, even when no id is public). `by` is not needed (always by trigger); `owner`, `scope`, `group_id` are `400`.
  - Only triggers with `visibility=public` are read. Every other id, private or nonexistent, is listed in `skipped_trigger_ids` and nothing tells the two apart. Same response shape and window clamp as `GET /api/v1/stats`; `truncated` is always `false`.
  - One grouped SQL pass, two statements per call whatever the number of ids, bounded to 10 s (`503`). Shares the public `stats` rate limit (per IP). At most 2 calls per client IP and 16 in total run at once per API instance; beyond that `429` (`too_many_requests`).
- `GET /api/v1/public/triggers/:id/events`: List public trigger events. Only the last 30 days before now are readable: an older `from` is moved to that bound (so is an older cursor with `sort=asc`), a window that ends before it returns an empty list, and an unreadable `from` or `to` is `400`. Query (all optional): `from` (default now minus 1 hour, oldest readable now minus 30 days), `to` (default now), `filter`, `sort`, `limit`, `cursor`. The same bound applies to a logged-in caller who reads the trigger only because it is public (see the public-only window below).
- `GET /api/v1/public/triggers/:id/metadata`: Get public trigger metadata schema: `{"trigger_id", "fields", "total_events_analyzed"}`. No `field_stats`, unlike the authenticated one (it would tell an anonymous visitor the cardinality of the data); `_*` keys are never in `fields`.
- `GET /api/v1/public/triggers/:id/geo` — Event counts per country and city of a public trigger
- `GET /api/v1/public/triggers/:id/panes`: Panes the managers of a public trigger made public, by `position`. Fields: `id`, `name`, `config`, `position`, `width` (no owner). A pane whose stored config reads a `_` key is left out, and so is a pane whose owner no longer has the manage right on the trigger: this is checked at each read, nothing is written, and the pane shows again if the right is given back. `404` when the trigger is private or unknown.
- `GET /api/v1/public/panes/:id/data`: Breakdown of a public pane, computed from its stored config: the visitor passes no axis, measure or filter. Same response as `GET /api/v1/events/breakdown`. Query (all optional): `from`, `to` (used when the pane has no range of its own, default last 24 h), `tz` (IANA, default UTC). The window is always bounded to the last 30 days before now: `from` is moved up to now minus 30 days when older, and a window that ends before that is `400`. A `map` pane is `400` (read `.../geo`). `404` when the pane is not public, its trigger is not public, or its owner no longer has the manage right on the trigger. At most 2 calls per client IP and 16 in total run at once per API instance; beyond that `429` (`too_many_requests`), like `GET /api/v1/public/stats`.
- `POST /api/v1/public/triggers/:id/events` — Track event on public trigger
- `POST /api/v1/public/triggers/:id/events/batch` — Track batch events on public trigger
- `GET /api/v1/public/trigger/:slug` — Get public trigger by slug
- `POST /api/v1/public/trigger/:slug` — Track event on public trigger by slug
- `POST /api/v1/public/trigger/:slug/batch` — Track batch events on public trigger by slug
- `GET /api/v1/public/events/stream/:id` — Stream public trigger events
- `GET /api/v1/public/events/stream/trigger/:slug` — Stream public trigger events by slug

Every `/api/v1/public/*` route above answers `404` when the instance has public triggers disabled
(`public_triggers.enabled`, off by default on the community edition). In that case `visibility=public` is also refused
on trigger create and update with `403 public_triggers_disabled`, and triggers already public in the database are
treated as private (see [configuration](./configuration.md#public-triggers)).

### System
- `GET /api/v1/system/features`: no auth, per-IP rate limited. `{"edition", "public_triggers", "signup"}`: whether public triggers are served and whether registrations are open
- `GET /health` — Health check
- `GET /metrics` — Prometheus metrics (optionally auth-protected)
- `GET /swagger/*` — Swagger UI documentation

## Auth by route

"JWT or key" means `Authorization: Bearer <access_token>` or `X-API-Key: <key>`. "JWT only" routes answer `403` to an API key. A scope is `<resource>:<action>:<target>` (`*` or an id); `manage` implies every action of its resource, `stats` and `write` imply `read`, `delete` implies `write`. `hit` is implied only by `manage` (and `admin`).

| Routes | Auth | Scope |
|--------|------|-------|
| `POST /auth/register`, `/auth/login`, `/auth/refresh`, `/auth/device/code`, `/token`, `/auth/cli/token`, `/auth/oidc/cli/confirm*`, `GET /auth/oidc/:id/cli/start` | none | none (per-IP limit, registration 5 per hour) |
| `GET /auth/me`, `POST /auth/logout`, `GET /account/usage`, `GET /system/info` | JWT or key | none |
| `PATCH /auth/me`, `POST /auth/password`, `/auth/logout-all`, `DELETE /auth/account`, `/auth/sessions*`, `GET /auth/login-history`, `/auth/device/lookup`, `/approve`, `/deny` | JWT only | none |
| `/keys*` | JWT only | none (`key:manage` opens nothing) |
| `GET /triggers` | JWT or key | `trigger:read:*` |
| `POST /triggers` | JWT or key | `trigger:create:*` or `trigger:manage:*` |
| `GET /triggers/:id` | JWT or key | `trigger:read:<id>` |
| `PATCH`, `DELETE /triggers/:id`, `/triggers/:id/access*`, `/triggers/:id/invitations*` | JWT or key | `trigger:manage:<id>` |
| `POST /triggers/:id/events`, `/events/batch` | JWT or key | `trigger:hit:<id>` |
| `GET /triggers/:id/stats`, `/events`, `/events/export`, `/metadata`, `/metadata/facets`, `/geo` | JWT or key | `trigger:stats:<id>` |
| `POST /triggers/:id/transfer`, `/triggers/:id/panes*`, `/groups/:id/panes*`, `/panes*` | JWT only | none (ownership or access is checked by the service) |
| `GET /events`, `/stats`, `/events/schema`, `/events/facets`, `/events/breakdown` | JWT or key | none on the route, `trigger:stats` checked per trigger |
| `GET /events/stream` | JWT or key | `trigger:stats:*` |
| `GET /events/stream/:id` | JWT or key | `trigger:stats:<id>` |
| `GET /groups`, `/groups/:id`, `/groups/:id/triggers` | JWT or key | `group:read:*` |
| `POST /groups`, `PATCH`, `DELETE /groups/:id` | JWT or key | `group:manage:*` |
| `GET /groups/:id/stats`, `/groups/:id/geo` | JWT or key | `group:stats:*` |
| `GET /tenants` | JWT or key | `tenant:read:*` |
| `POST /tenants` | JWT or key | `tenant:admin:*` |
| `GET /tenants/:id`, `/members`, `POST /tenants/:id/leave` | JWT or key | `tenant:read:<id>` |
| `PATCH /tenants/:id` | JWT or key | `tenant:write:<id>` |
| `DELETE /tenants/:id` | JWT or key | `tenant:delete:<id>` |
| `PATCH`, `DELETE /tenants/:id/members/:mid`, `/tenants/:id/invitations*` | JWT or key | `tenant:admin:<id>` |
| `POST /invitations/:token/accept`, `POST /tenants/invitations/:token/accept` | JWT or key | none |
| `GET /tenants/invitations/:token` | JWT or key | none |
| `/public/*` | none | none (per-IP limits: 30 req/min, 120 req/min for stats) |

Rate limits: authenticated requests are limited per account and per plan (not at all when plans are disabled, see [editions](./features/editions.md)), public routes per IP. Responses carry `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset` (Unix timestamp, end of the current minute) and `X-RateLimit-Type`; there is no `Retry-After` header. Plan values are in `api/internal/core/domain/plan.go`.

## Errors

Errors are `{"error": "<code>", "message": "..."}`. A JSON body carrying a field the endpoint does not declare is a `400` `unknown_field` whose message names the field (`unknown field "icon"`); `metadata` objects are free-form and never rejected for their keys. A body that breaks a validation rule of its endpoint (required field, bound, allowed value, UUID format) is a `400` `invalid_request` whose message names the field and the rule (`field "expires_in_hours" must be at most 720`).

## Auth details

See `docs/auth.md` for full specification: password auth flow, JWT structure, API key scopes, rate limiting.
