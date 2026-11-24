# Configuration

## API (config.yaml)

Copy `api/config.yaml.example` → `api/config.yaml`. Override with `OSTRAKON_*` env vars.

Only single-word field names and manually handled vars are supported via env.
Fields with underscores (e.g. `ssl_mode`) must be set in config.yaml.
Exceptions handled manually: `OSTRAKON_SERVER_TRUSTED_PROXIES`, `OSTRAKON_SERVER_PROXY_HEADER`, `OSTRAKON_COOKIE_SECURE`,
`OSTRAKON_COOKIE_DOMAIN`, `OSTRAKON_AUTH_OSP_PEPPER`, `OSTRAKON_AUTH_JWT_SECRET` and `OSTRAKON_SERVER_METRICS_SECRET`.

### JWT secret

`auth.jwt_secret` signs the access tokens. Set it with `OSTRAKON_AUTH_JWT_SECRET` (legacy
`BECOUNTED_AUTH_JWT_SECRET` still works and logs a deprecation warning; `OSTRAKON_` wins when both are set) or in the
config file. The environment wins over config.yaml. The value is never logged.

The API refuses to start when the secret is:

- empty;
- shorter than 32 bytes;
- a known placeholder (`change-me`, `changeme`, `secret`, `password`, the values shipped in the example files...);
- an unexpanded `${...}` reference. config.yaml is not shell-expanded, so `jwt_secret: "${JWT_SECRET}"` would be used
  literally.

The error names the key, never the value. Generate one with `openssl rand -base64 48`.

Prod switch plan: the secret comes from the environment or from the mounted config, never from the repo
(`docker/api/config.prod.yaml` has no `jwt_secret`). Prod today keeps its real secret in the mounted config, so nothing
changes at deploy. Changing the secret invalidates every session (access tokens, 15m, and refresh tokens, 168h): announce
it before doing it.

```bash
# Server
OSTRAKON_SERVER_HOST=0.0.0.0
OSTRAKON_SERVER_PORT=3000
OSTRAKON_SERVER_TRUSTED_PROXIES=127.0.0.1,::1    # comma-separated CIDRs
OSTRAKON_SERVER_PROXY_HEADER=X-Forwarded-For         # header carrying the client IP; empty = disabled

# Database
OSTRAKON_DATABASE_HOST=localhost
OSTRAKON_DATABASE_PORT=5432
OSTRAKON_DATABASE_USER=becounted
OSTRAKON_DATABASE_PASSWORD=becounted
OSTRAKON_DATABASE_DATABASE=becounted
# Pool and identity: multi-word keys, set them in config.yaml (not via env)
#   database.max_open_conns (default 10)  pool max. Keep it <= Postgres max_connections - 5: the margin
#     is left free for psql, pg_dump and the metrics scraper. At startup the API reads
#     `SHOW max_connections` and logs a warning (never fatal) when the pool max is above that
#     limit; if it cannot read it, it logs that and starts anyway.
#   database.max_idle_conns (default 10)  pool min (connections kept open), must be <= max_open_conns
#   database.application_name (default ostrakon-api)  shown in pg_stat_activity. Falls back to the
#     PGAPPNAME env var when unset in config; an application_name already in the DSN is left alone.

# Redis (optional, falls back to in-memory)
OSTRAKON_REDIS_HOST=localhost
OSTRAKON_REDIS_PORT=6379
OSTRAKON_REDIS_PASSWORD=
OSTRAKON_REDIS_DB=0

# Client IP behind a reverse proxy (server.proxy_header, server.trusted_proxies):
#   The proxy header is honoured ONLY when the TCP peer is in trusted_proxies (CIDRs or IPs, default
#   127.0.0.1 and ::1). Otherwise the client IP is the TCP peer (RemoteAddr), so without a trusted_proxies
#   config matching your proxy behaviour is unchanged: every request appears to come from the proxy.
#   With a multi-valued X-Forwarded-For the retained IP is the RIGHTMOST entry that is not a trusted
#   proxy (the leftmost entries are client-forgeable). Malformed entries fall back to the peer address.
#   In Docker prod set trusted_proxies to the becounted-internal subnet only, never 0.0.0.0/0: a too
#   broad list lets any host in range spoof its IP. The proxy must overwrite, not append, the header.
#   This feeds _source_ip, GeoIP, per-IP rate limits, public quotas, sessions and login events.

# Auth (set JWT secret in config.yaml — only single-word fields work via env)
OSTRAKON_AUTH_OSP_PEPPER=your-secret-osp-pepper  # required; also settable in config.yaml as osp_pepper
#   Required by ALL entry points (serve, migrate, db) — startup fails closed if missing or <32 chars.
#   The OSP blind index is HMAC-SHA256 keyed by this pepper. Legacy SHA-256 indexes are lazily
#   re-keyed on each account's next successful login; an account that never logs in again keeps
#   the legacy index (the fallback path stays as long as any pre-migration account exists).
# Refresh reuse grace: auth.refresh_reuse_grace in config.yaml (default 10s, 0 disables). A replay of a
#   just-rotated refresh token inside the window gets an access token only (concurrent tabs);
#   outside it, reuse detection revokes the session. Multi-word key: not settable via env.
OSTRAKON_COOKIE_NAME=bc_refresh
OSTRAKON_COOKIE_DOMAIN=
OSTRAKON_COOKIE_SECURE=true  # default true; set false only for plain-HTTP local dev (the dev stack config does). Never inferred from X-Forwarded-Proto
OSTRAKON_COOKIE_PATH=/api/v1/auth

# SSE
OSTRAKON_SSE_ENABLED=true

# CORS
OSTRAKON_CORS_ORIGINS=http://localhost:3000,http://127.0.0.1:3000

# GeoIP
OSTRAKON_GEOIP_ENABLED=false

# Logging
OSTRAKON_LOG_LEVEL=info
```

See `api/config.yaml.example` for full reference with comments.

`metrics.collect_interval` (default `5m`, minimum `10s`, config.yaml only) sets how often the business gauges of `/metrics` are re-counted. See [Metrics](./features/metrics.md).

`sse.event_stream_max_rate` (default `100`, minimum `1`) caps, per connection, the events per second of a per-event stream (`?mode=events`). Above the cap events are dropped and counted (a `dropped` message tells the client), and a connection that stays over it for 30 s is closed. It does not apply to the default aggregated stream.

`retention.cleanup_interval` (default `1h`, minimum `1m`, config.yaml only) sets how often the retention worker purges expired data: events, refresh tokens, sessions, and expired unused tenant and trigger invitations. Each run logs the number of deleted tenant invitations (count only). Several replicas can run it at once: the deletes are idempotent.

`stats.timeout` (default `10s`, minimum `1s`, env `OSTRAKON_STATS_TIMEOUT` or `stats.timeout` in config.yaml) bounds the query of `GET /triggers/:id/stats`, `GET /groups/:id/stats` and `GET /public/triggers/:id/stats`. Past it the query is cancelled, its pool connection is released, a `stats request timed out` warning is logged and the call answers `503` `stats_timeout`. `GET /stats`, `GET /public/stats` and the breakdown, schema and facets calls keep their own fixed 10 s bound.

## Web

| Variable | Default | Description |
|----------|---------|-------------|
| `VITE_API_BASE_URL` | `/api/v1` | API base URL (proxied by Caddy in prod) |

## Docker (root .env)

Copy `.env.example` → `.env`:

```bash
POSTGRES_USER=becounted
POSTGRES_PASSWORD=becounted
POSTGRES_DB=becounted
JWT_SECRET=your-secret-key-at-least-32-chars
OSP_PEPPER=your-secret-osp-pepper-at-least-32-chars  # prod compose: ${OSP_PEPPER:?OSP_PEPPER is required}
DOMAIN=example.com
```

## Web image (Caddy)

The web image ships `docker/Caddyfile` as `/etc/caddy/Caddyfile` (copied by `web/Dockerfile`, no mount needed).
Variables read by it:

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTPS_ENABLED` | `off` | `auto_https` mode |
| `TRUSTED_PROXIES` | empty | Peers allowed to set the client IP through `X-Forwarded-For`: CIDRs or IPs separated by spaces |

`TRUSTED_PROXIES` (the Caddy end of the client IP chain):

- Empty (default, self-host): Caddy trusts nobody. The client IP is the TCP peer and any `X-Forwarded-For` sent by a client is ignored.
- Behind another proxy (Traefik, a load balancer): list its address, e.g. `TRUSTED_PROXIES=192.0.2.20/32`, several entries as `TRUSTED_PROXIES="192.0.2.20/32 10.0.0.0/8"`. Caddy then takes the client IP from the `X-Forwarded-For` that proxy sends. Never list a range you do not control.
- Caddy always overwrites `X-Real-IP` and `X-Forwarded-For` towards the API with that client IP and strips `Cf-Connecting-Ip`.
- The API end is separate: it honours `X-Forwarded-For` only from the peers in `OSTRAKON_SERVER_TRUSTED_PROXIES` (above), which must contain Caddy (the `becounted-internal` subnet). Both ends must be set for the real client IP to reach the API.
- Without the Caddy end, behind a proxy every request looks like it comes from that proxy: per-IP rate limits and public quotas share one bucket, GeoIP resolves the proxy, and `_source_ip` is the proxy (INFRA-23, BEC-218).

Request metrics are served on port 9180 (`/metrics`, Caddy's own metrics, not the API's). The image only exposes 80 and 443: the port is reachable only if the deployment publishes it. The prod compose does not.

The prod compose passes `TRUSTED_PROXIES` through (`${TRUSTED_PROXIES:-}`). The official deployment is not switched to the image's Caddyfile by this change.

## Dev config

Dev config lives at `docker/api/config.yaml`. Docker Compose files in `docker/`.

## Dev seed

`make seed-geo ARGS="--account <uuid> --count 500"` (or `--trigger <id|public slug>`) inserts geolocated events (`_geo_*` metadata, ~30 countries, last 30 days) so the GeoMap has data; dev stack only (`OSTRAKON_ENV=dev`), re-run to add more.

## Change an account plan (manual SQL)

There is no endpoint, command or UI to change a plan (BEC-299). The operator does it by hand in SQL, on the database, with the API running.

### Which column

Two plan columns exist. They are independent.

| Column | Type | What it drives |
|--------|------|----------------|
| `accounts.plan` | enum `plan_tier` (`free`, `premium`, `enterprise`, `admin`) | rate limits, retention of new events, monthly event cap, triggers owned by the account, number of tenants the account can create |
| `tenants.plan` | `VARCHAR(20)`, no `CHECK` | triggers owned by that tenant, retention of events of that tenant's triggers |

Both are `free` at creation. This runbook changes `accounts.plan`. Changing an account plan does not touch its tenants: a tenant keeps its own plan until you update `tenants.plan` with the same pattern (`UPDATE tenants SET plan = ... WHERE id = ...`).

`tenants.plan` is not constrained by the database. A value that is not in the table below is read as `free` by the API (`GetPlanLimits` default branch), so type it carefully.

### Valid values and limits

Source: `api/internal/core/domain/plan.go` (`GetPlanLimits`, `GetEventMaxForPlan`). A guard test (`TestPlanDocMatchesPlanLimits`) fails when this table drifts from the code.

<!-- plan-table:start -->
| Plan | Max tenants | Max triggers | Read RPM | Write RPM | Stats RPM | Ingest RPM | Retention | Events/month |
|------|-------------|--------------|----------|-----------|-----------|------------|-----------|--------------|
| `free` | 1 | 5 | 120 | 60 | 600 | 300 | 7 days | 10000 |
| `premium` | 10 | 100 | 6000 | 3000 | 12000 | 10000 | 1 year | 1000000 |
| `enterprise` | 50 | 500 | 30000 | 15000 | 60000 | 50000 | 3 years | 10000000 |
| `admin` | unlimited | unlimited | unlimited | unlimited | unlimited | unlimited | 10 years | unlimited |
<!-- plan-table:end -->

Max triggers applies per owner: an account for the triggers it owns, a tenant for the triggers it owns.

### Procedure

Find the account by its UUID (the API only stores a passphrase hash, there is no name or email to search). Use a psql session on the database, not the API.

```sql
-- 1. current plan
SELECT id, plan, created_at, deletion_requested_at
FROM accounts
WHERE id = '00000000-0000-0000-0000-000000000000';

-- 2. change it, in a transaction
BEGIN;

UPDATE accounts
SET plan = 'premium'
WHERE id = '00000000-0000-0000-0000-000000000000'
RETURNING id, plan;
-- expect exactly 1 row. 0 rows: wrong id, ROLLBACK.

COMMIT;

-- 3. check
SELECT id, plan FROM accounts
WHERE id = '00000000-0000-0000-0000-000000000000';
```

A value outside the enum fails with `invalid input value for enum plan_tier`, nothing is written. `accounts.plan` is `NOT NULL`, never set it to `NULL`.

Before a downgrade, count what the account holds (see the next section):

```sql
SELECT
  (SELECT COUNT(*) FROM tenants  WHERE owner_id = '00000000-0000-0000-0000-000000000000') AS tenants,
  (SELECT COUNT(*) FROM triggers WHERE owner_type = 'account'
                                  AND owner_id = '00000000-0000-0000-0000-000000000000') AS triggers;
```

### Downgrade: account already above the new limits

Nothing is deleted or disabled. Limits are checked only at creation:

- Tenants: `TenantService.Create` counts the account's tenants (`TenantRepository.CountByOwnerID`) and refuses when `Account.CanCreateTenant(count)` is false (`count < MaxTenants`). The API answers `403 limit_reached`. Existing tenants stay and keep working.
- Triggers: `TriggerService.Create` counts the account's triggers (`TriggerRepository.CountByAccountID`) and refuses when `Account.CanCreateTrigger(count)` is false. The API answers `403 limit_reached`. Existing triggers stay, and ingestion into them keeps working.
- Tenant triggers use `tenants.plan`, not the account plan (`TriggerService.Create`, tenant branch, `Tenant.CanCreateTrigger`).
- The new rate limits apply on the next request that carries a refreshed plan (see below).
- Retention: each event gets its `expires_at` at ingestion from the owner's plan (`domain.NewEvent` with `EventService.resolveOwnerPlan`: the account plan for account triggers, `tenants.plan` for tenant triggers). Events already stored keep their `expires_at`. Only new events use the new retention. Nothing rewrites old ones.

To get back under the limit the user deletes triggers or tenants themselves.

### Does the API see the change

No restart and no cache flush. The plan reaches the request in two ways, both bounded in time:

| Path | Where the plan comes from | Delay |
|------|---------------------------|-------|
| JWT (web, `ostra` login) | `plan` claim signed in the token (`JWTService.Generate`, read back in `AuthMiddleware.authenticateJWT`) | until the token expires, 15 minutes by default (`JWTExpiry`). A refresh re-reads the DB (`AuthService.Refresh`) and signs the new plan |
| API key | Redis cache `CachedAPIKey.Plan` (`AuthMiddleware.authenticateAPIKey`), TTL 5 minutes (`apiKeyCacheTTL`) | up to 5 minutes. On a cache miss, or with no Redis, the account row is read |

What the plan on the request drives is the rate limit (`middleware/ratelimit.go`, `GetPlanLimits(auth.Plan)`). So rate limits follow the change within 15 minutes at most.

Everything else reads the account row on each call, so it is immediate: tenant and trigger creation (`TenantService.Create`, `TriggerService.Create`), the retention of new events (`EventService.resolveOwnerPlan`), `GET /auth/me` and the usage stats (`AuthService.GetAccount`, `GetUsage`).

To force it before the delay: nothing to do for a JWT (the user logs in again or waits for the refresh). For an API key, delete its Redis entry (`cache:apikey:` plus the SHA-256 of the key, `apiKeyCachePrefix` in `adapter/storage/redis/cache.go`) or wait 5 minutes. A flush is not needed.

## Renamed from Ostrakon (transition)

The project was renamed from Ostrakon to Ostrakon. Everything below still works during the transition, so
an existing deployment keeps running with no change. Each fallback is meant to be removed later.

| What | New | Still accepted | Behaviour |
|------|-----|----------------|-----------|
| API env vars | `OSTRAKON_*` | `BECOUNTED_*` | Read as a fallback. Each one present logs `deprecated environment variable` (name only, never the value). `OSTRAKON_<NAME>` wins when both are set for the same name, and the legacy one is then logged as ignored. Applies to every variable, including `OSTRAKON_ENV`. |
| Docs build dir (web build) | `OSTRAKON_DOCS_DIR` | `OSTRAKON_DOCS_DIR` | Read as a fallback by `web/vite.config.ts`. |
| CLI config dir | `~/.config/ostra/` (`config.yaml`, `auth.json`) | `~/.config/bctl/` | A file missing from the new directory is read from the old one, with a one-time stderr message giving the `mv` command. Saving always writes to the new directory. |
| CLI binary | `ostra` | `bctl` | The release archive ships `bctl` (same binary). Run under that name it prints a deprecation notice on stderr. `install.sh` and `update` still fetch the `bctl_*` archives from the download site and install `bctl`, until the site is moved. |
| CLI env vars | `BCTL_*` | | Unchanged, not renamed yet. |
| Container images | `registry.example.com/ostrakon-{api,web}` | `registry.example.com/becounted-{api,web}` | CI and release push both names (including `:prod`). The prod compose and `deploy.yml` still pull the old names, the only ones that exist for older versions. |

The prod compose keeps passing `BECOUNTED_*` variables to the `becounted-api` image: a rollback to a version
older than the rename reads nothing else, and the current image accepts them through the fallback. Expect one
`deprecated environment variable` warning per variable in the prod API log until the cutover to
`OSTRAKON_*` and `ostrakon-*` images. The dev compose builds the image locally and uses `OSTRAKON_*`.

CLI file resolution is per file, and writes go where the file was read. While `~/.config/ostra/<file>` is missing
and `~/.config/bctl/<file>` exists, that legacy file is read and also written back (config edits, `auth login`,
token refresh), so the migration is never forced: move the files yourself with the `mv` command printed on stderr.
Mixed states work: `config.yaml` in `ostra/` with `auth.json` still in `bctl/`. `config set` is the one exception,
it saves `config.yaml` to `ostra/`.

Left on purpose, not part of the rename:

- Postgres database, user and volumes (`becounted`), compose service, container and network names
  (`becounted-api`, `becounted-internal`...), the Komodo stack name and the prod domain
  (`ostrakon.dev`, also the default CLI endpoint).
- The Prometheus metric names (`becounted_*`), so dashboards and alerts keep working.
- The `X-Becounted-Client-Id` HTTP header (contract between the web app and the API).
- Browser storage keys (`bc-auth`, `bc-theme`...): they never carried the old name, so sessions and
  preferences survive unchanged.
- Old migrations (comments mention `ostrakon-api migrate`, now `ostrakon-api migrate`) and the CHANGELOG history.
