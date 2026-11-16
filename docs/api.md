# API Overview

Swagger/OpenAPI docs served at `/swagger/` when the API is running.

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

### API Keys
- `GET /api/v1/keys` — List API keys
- `POST /api/v1/keys` — Create API key
- `DELETE /api/v1/keys/:id` — Revoke API key

### Triggers
- `GET /api/v1/triggers` — List triggers
- `POST /api/v1/triggers` — Create trigger
- `GET /api/v1/triggers/:id` — Get trigger
- `PATCH /api/v1/triggers/:id` — Update trigger
- `DELETE /api/v1/triggers/:id` — Delete trigger

### Events (nested under triggers)
- `POST /api/v1/triggers/:id/events` — Track single event
- `POST /api/v1/triggers/:id/events/batch` — Track multiple events
- `GET /api/v1/triggers/:id/stats` — Get event statistics
- `GET /api/v1/triggers/:id/events` — List events for a trigger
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
- `GET /api/v1/tenants` — List tenants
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
- `POST /api/v1/groups` — Create group
- `GET /api/v1/groups/:id` — Get group
- `PATCH /api/v1/groups/:id` — Update group
- `DELETE /api/v1/groups/:id` — Delete group
- `GET /api/v1/groups/:id/triggers` — List triggers in group
- `GET /api/v1/groups/:id/stats` — Get group statistics
- `GET /api/v1/groups/:id/geo` — Get group geo breakdown (countries + cities, `from`/`to`/`filter`)

### SSE (Server-Sent Events, authenticated)
- `GET /api/v1/events/stream` — Stream all events
- `GET /api/v1/events/stream/:id` — Stream events for specific trigger

### Public Endpoints (no auth, IP rate-limited)
- `GET /api/v1/public/triggers` — List public triggers
- `GET /api/v1/public/triggers/:id` — Get public trigger
- `GET /api/v1/public/triggers/:id/stats` — Get public trigger stats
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
