# Configuration

## API (config.yaml)

Copy `api/config.yaml.example` → `api/config.yaml`. Override with `OSTRAKON_*` env vars.

### Environment variables

Every config key can be set from the environment. The name is the key path, uppercased, with `.` replaced by `_`:
`database.ssl_mode` is `OSTRAKON_DATABASE_SSL_MODE`, `server.read_timeout` is `OSTRAKON_SERVER_READ_TIMEOUT`. The name
comes from the real key (by reflection over the config struct in `api/internal/config`), not from a `_` to `.` replace,
so keys with underscores work. [Reference table of all keys](#config-key-reference) below.

- Precedence: the first non-empty of `OSTRAKON_*` then legacy `BECOUNTED_*`, then `config.yaml`, then the default.
  An empty `OSTRAKON_X` next to a non-empty `BECOUNTED_X` uses the legacy value (and logs the deprecation warning).
- Values: durations as `7s`, `15m`, `168h`; booleans as `true`/`false`/`1`/`0`; lists comma-separated without
  spaces (`10.0.0.0/8,172.16.0.0/12`, no trimming); integers in decimal. A value that does not parse fails startup.
- An empty value counts as unset (a compose `${VAR:-}` passes one), so it never blanks a key from `config.yaml`.
  The one exception is `server.proxy_header`: when neither prefix has a non-empty value and at least one is set
  (empty), the header is disabled.
- Two different keys could give the same name (`a.b_c` and `a_b.c` both give `A_B_C`). A test fails when that happens,
  so a name always resolves to exactly one key. A test also fails when a config field has no env var: add a field with
  a `koanf` tag and it gets one, add one without a tag or of an unsupported type (`map`, nested slice...) and the build
  of the table fails.
- Unknown variable: any `OSTRAKON_*` or `BECOUNTED_*` variable that is neither in the table nor allowlisted logs
  `unknown environment variable ignored` at startup (name only, never the value) and is otherwise ignored. It never
  stops the API. Allowlist (carry the prefix, not config keys): `ENV` (guard of the dev-only seed commands, read by the
  API) and `DOCS_DIR` (web build only). The CLI `OSTRA_*` / `BCTL_*` variables are read by `ostra`, not by the API. Add to `nonConfigEnv` in
  `api/internal/config/envkeys.go` when a new non-config variable appears.
- The deprecation warning for `BECOUNTED_*` is unchanged (name and replacement, never the value).
- No key is handled by hand any more: `OSTRAKON_SERVER_TRUSTED_PROXIES`, `..._PROXY_HEADER`, `..._COOKIE_SECURE`,
  `..._COOKIE_DOMAIN`, `..._AUTH_OSP_PEPPER`, `..._AUTH_JWT_SECRET` and `..._SERVER_METRICS_SECRET` go through the same
  generic mapping (their dedicated code was removed).

### Config key reference

Generated from the config struct. `make` does not regenerate it: after changing `api/internal/config/config.go` run

```bash
cd api && go test ./internal/config -run TestConfigurationDocKeyTable -update
```

`make test` fails (`TestConfigurationDocKeyTable`) when the table is stale. Secrets have no default (empty).

<!-- config-keys:start -->
| Key | Env var | Legacy env var | Type | Default |
|-----|---------|----------------|------|---------|
| `edition` | `OSTRAKON_EDITION` | `BECOUNTED_EDITION` | string | `community` |
| `plans.enabled` | `OSTRAKON_PLANS_ENABLED` | `BECOUNTED_PLANS_ENABLED` | boolean | (empty) |
| `signup.enabled` | `OSTRAKON_SIGNUP_ENABLED` | `BECOUNTED_SIGNUP_ENABLED` | boolean | `true` |
| `server.host` | `OSTRAKON_SERVER_HOST` | `BECOUNTED_SERVER_HOST` | string | `0.0.0.0` |
| `server.port` | `OSTRAKON_SERVER_PORT` | `BECOUNTED_SERVER_PORT` | integer | `3000` |
| `server.read_timeout` | `OSTRAKON_SERVER_READ_TIMEOUT` | `BECOUNTED_SERVER_READ_TIMEOUT` | duration | `5s` |
| `server.write_timeout` | `OSTRAKON_SERVER_WRITE_TIMEOUT` | `BECOUNTED_SERVER_WRITE_TIMEOUT` | duration | `10s` |
| `server.shutdown_timeout` | `OSTRAKON_SERVER_SHUTDOWN_TIMEOUT` | `BECOUNTED_SERVER_SHUTDOWN_TIMEOUT` | duration | `30s` |
| `server.swagger_host` | `OSTRAKON_SERVER_SWAGGER_HOST` | `BECOUNTED_SERVER_SWAGGER_HOST` | string | `localhost:3000` |
| `server.metrics_secret` | `OSTRAKON_SERVER_METRICS_SECRET` | `BECOUNTED_SERVER_METRICS_SECRET` | string | (empty) |
| `server.trusted_proxies` | `OSTRAKON_SERVER_TRUSTED_PROXIES` | `BECOUNTED_SERVER_TRUSTED_PROXIES` | string list | `127.0.0.1,::1` |
| `server.proxy_header` | `OSTRAKON_SERVER_PROXY_HEADER` | `BECOUNTED_SERVER_PROXY_HEADER` | string | `X-Forwarded-For` |
| `database.host` | `OSTRAKON_DATABASE_HOST` | `BECOUNTED_DATABASE_HOST` | string | `localhost` |
| `database.port` | `OSTRAKON_DATABASE_PORT` | `BECOUNTED_DATABASE_PORT` | integer | `5432` |
| `database.user` | `OSTRAKON_DATABASE_USER` | `BECOUNTED_DATABASE_USER` | string | `becounted` |
| `database.password` | `OSTRAKON_DATABASE_PASSWORD` | `BECOUNTED_DATABASE_PASSWORD` | string | (empty) |
| `database.database` | `OSTRAKON_DATABASE_DATABASE` | `BECOUNTED_DATABASE_DATABASE` | string | `becounted` |
| `database.ssl_mode` | `OSTRAKON_DATABASE_SSL_MODE` | `BECOUNTED_DATABASE_SSL_MODE` | string | `disable` |
| `database.max_open_conns` | `OSTRAKON_DATABASE_MAX_OPEN_CONNS` | `BECOUNTED_DATABASE_MAX_OPEN_CONNS` | integer | `10` |
| `database.max_idle_conns` | `OSTRAKON_DATABASE_MAX_IDLE_CONNS` | `BECOUNTED_DATABASE_MAX_IDLE_CONNS` | integer | `10` |
| `database.conn_max_lifetime` | `OSTRAKON_DATABASE_CONN_MAX_LIFETIME` | `BECOUNTED_DATABASE_CONN_MAX_LIFETIME` | duration | `5m0s` |
| `database.auto_migrate` | `OSTRAKON_DATABASE_AUTO_MIGRATE` | `BECOUNTED_DATABASE_AUTO_MIGRATE` | boolean | `true` |
| `database.application_name` | `OSTRAKON_DATABASE_APPLICATION_NAME` | `BECOUNTED_DATABASE_APPLICATION_NAME` | string | (empty) |
| `redis.host` | `OSTRAKON_REDIS_HOST` | `BECOUNTED_REDIS_HOST` | string | `localhost` |
| `redis.port` | `OSTRAKON_REDIS_PORT` | `BECOUNTED_REDIS_PORT` | integer | `6379` |
| `redis.password` | `OSTRAKON_REDIS_PASSWORD` | `BECOUNTED_REDIS_PASSWORD` | string | (empty) |
| `redis.db` | `OSTRAKON_REDIS_DB` | `BECOUNTED_REDIS_DB` | integer | `0` |
| `auth.jwt_secret` | `OSTRAKON_AUTH_JWT_SECRET` | `BECOUNTED_AUTH_JWT_SECRET` | string | (empty) |
| `auth.osp_pepper` | `OSTRAKON_AUTH_OSP_PEPPER` | `BECOUNTED_AUTH_OSP_PEPPER` | string | (empty) |
| `auth.jwt_expiry` | `OSTRAKON_AUTH_JWT_EXPIRY` | `BECOUNTED_AUTH_JWT_EXPIRY` | duration | `15m0s` |
| `auth.refresh_expiry` | `OSTRAKON_AUTH_REFRESH_EXPIRY` | `BECOUNTED_AUTH_REFRESH_EXPIRY` | duration | `168h0m0s` |
| `auth.refresh_reuse_grace` | `OSTRAKON_AUTH_REFRESH_REUSE_GRACE` | `BECOUNTED_AUTH_REFRESH_REUSE_GRACE` | duration | `10s` |
| `auth.osp_length` | `OSTRAKON_AUTH_OSP_LENGTH` | `BECOUNTED_AUTH_OSP_LENGTH` | integer | `16` |
| `auth.argon_memory` | `OSTRAKON_AUTH_ARGON_MEMORY` | `BECOUNTED_AUTH_ARGON_MEMORY` | integer | `65536` |
| `auth.argon_iterations` | `OSTRAKON_AUTH_ARGON_ITERATIONS` | `BECOUNTED_AUTH_ARGON_ITERATIONS` | integer | `3` |
| `auth.argon_parallelism` | `OSTRAKON_AUTH_ARGON_PARALLELISM` | `BECOUNTED_AUTH_ARGON_PARALLELISM` | integer | `2` |
| `auth.argon_salt_length` | `OSTRAKON_AUTH_ARGON_SALT_LENGTH` | `BECOUNTED_AUTH_ARGON_SALT_LENGTH` | integer | `16` |
| `auth.argon_key_length` | `OSTRAKON_AUTH_ARGON_KEY_LENGTH` | `BECOUNTED_AUTH_ARGON_KEY_LENGTH` | integer | `32` |
| `buffer.size` | `OSTRAKON_BUFFER_SIZE` | `BECOUNTED_BUFFER_SIZE` | integer | `10000` |
| `buffer.batch_size` | `OSTRAKON_BUFFER_BATCH_SIZE` | `BECOUNTED_BUFFER_BATCH_SIZE` | integer | `500` |
| `buffer.flush_interval` | `OSTRAKON_BUFFER_FLUSH_INTERVAL` | `BECOUNTED_BUFFER_FLUSH_INTERVAL` | duration | `1s` |
| `buffer.workers` | `OSTRAKON_BUFFER_WORKERS` | `BECOUNTED_BUFFER_WORKERS` | integer | `4` |
| `geoip.enabled` | `OSTRAKON_GEOIP_ENABLED` | `BECOUNTED_GEOIP_ENABLED` | boolean | `false` |
| `geoip.database` | `OSTRAKON_GEOIP_DATABASE` | `BECOUNTED_GEOIP_DATABASE` | string | (empty) |
| `sse.enabled` | `OSTRAKON_SSE_ENABLED` | `BECOUNTED_SSE_ENABLED` | boolean | `true` |
| `sse.max_clients` | `OSTRAKON_SSE_MAX_CLIENTS` | `BECOUNTED_SSE_MAX_CLIENTS` | integer | `50000` |
| `sse.max_clients_per_user` | `OSTRAKON_SSE_MAX_CLIENTS_PER_USER` | `BECOUNTED_SSE_MAX_CLIENTS_PER_USER` | integer | `10` |
| `sse.heartbeat_interval` | `OSTRAKON_SSE_HEARTBEAT_INTERVAL` | `BECOUNTED_SSE_HEARTBEAT_INTERVAL` | duration | `30s` |
| `sse.client_buffer_size` | `OSTRAKON_SSE_CLIENT_BUFFER_SIZE` | `BECOUNTED_SSE_CLIENT_BUFFER_SIZE` | integer | `1000` |
| `sse.batch_size` | `OSTRAKON_SSE_BATCH_SIZE` | `BECOUNTED_SSE_BATCH_SIZE` | integer | `100` |
| `sse.batch_delay` | `OSTRAKON_SSE_BATCH_DELAY` | `BECOUNTED_SSE_BATCH_DELAY` | duration | `10ms` |
| `sse.event_stream_max_rate` | `OSTRAKON_SSE_EVENT_STREAM_MAX_RATE` | `BECOUNTED_SSE_EVENT_STREAM_MAX_RATE` | integer | `100` |
| `cors.origins` | `OSTRAKON_CORS_ORIGINS` | `BECOUNTED_CORS_ORIGINS` | string | `http://localhost:3000,http://127.0.0.1:3000` |
| `cookie.name` | `OSTRAKON_COOKIE_NAME` | `BECOUNTED_COOKIE_NAME` | string | `bc_refresh` |
| `cookie.domain` | `OSTRAKON_COOKIE_DOMAIN` | `BECOUNTED_COOKIE_DOMAIN` | string | (empty) |
| `cookie.secure` | `OSTRAKON_COOKIE_SECURE` | `BECOUNTED_COOKIE_SECURE` | boolean | `true` |
| `cookie.same_site` | `OSTRAKON_COOKIE_SAME_SITE` | `BECOUNTED_COOKIE_SAME_SITE` | string | `lax` |
| `cookie.path` | `OSTRAKON_COOKIE_PATH` | `BECOUNTED_COOKIE_PATH` | string | `/api/v1/auth` |
| `log.level` | `OSTRAKON_LOG_LEVEL` | `BECOUNTED_LOG_LEVEL` | string | `info` |
| `metrics.collect_interval` | `OSTRAKON_METRICS_COLLECT_INTERVAL` | `BECOUNTED_METRICS_COLLECT_INTERVAL` | duration | `5m0s` |
| `retention.cleanup_interval` | `OSTRAKON_RETENTION_CLEANUP_INTERVAL` | `BECOUNTED_RETENTION_CLEANUP_INTERVAL` | duration | `1h0m0s` |
| `stats.timeout` | `OSTRAKON_STATS_TIMEOUT` | `BECOUNTED_STATS_TIMEOUT` | duration | `10s` |
<!-- config-keys:end -->

### Edition and plans (BEC-316)

One binary serves the hosted service and the self-hosted one. Only the configuration tells them apart. Semantics, the
list of what plans disabled lifts and the front behaviour are in [Editions](./features/editions.md).

| Key | Values | Default |
|-----|--------|---------|
| `edition` | `community`, `saas` | `community` |
| `plans.enabled` | `true`, `false`, or unset | unset |

- `plans.enabled` unset follows the edition: `false` for `community`, `true` for `saas`. An explicit value always
  wins, whatever the edition (`edition: saas` with `plans.enabled: false` runs without limits, `edition: community`
  with `plans.enabled: true` enforces them). Internally the key is a tri-state (`*bool`), so an unset key and an
  explicit `false` stay distinguishable; the key table below shows an empty default for that reason.
- An unknown `edition` stops startup with `edition must be one of: community, saas`. The offending value is not
  echoed. An empty value in the config file is refused too; an empty environment variable counts as unset.
- Env vars: `OSTRAKON_EDITION`, `OSTRAKON_PLANS_ENABLED`, and the legacy `BECOUNTED_EDITION`,
  `BECOUNTED_PLANS_ENABLED` as fallback (same rules as every other key).
- The effective value is logged at startup (`edition`, `plans.enabled`) and returned by `GET /api/v1/system/info`.
- A community instance has no crippled feature: the same code runs, the plan limits and quotas are simply not applied.

- Whenever plans end up disabled (community, or saas with an explicit `plans.enabled: false`), startup logs one WARN
  line: `plans are disabled: no plan limits and no quotas are applied ...`.
- Startup guard: with plans disabled, the API refuses to start when the database holds an account on a paid plan
  (`premium`, `enterprise`; `free`, `admin` and the reserved system account do not count, so the bootstrap admin never
  blocks its own instance). The check runs after the migrations, so it passes on a brand new database. The error is
  `refusing to start: plans are disabled but the database has accounts on a paid plan; set edition: saas
  (OSTRAKON_EDITION) or plans.enabled: true (OSTRAKON_PLANS_ENABLED)` and names no account. It fails closed: if the
  check itself cannot query the database, startup stops too. There is no bypass flag: fix the configuration.
- Release prerequisite (hosted instance): infra must set `edition: saas` and `plans.enabled: true` in the mounted prod
  `config.yaml` (or `OSTRAKON_EDITION` / `OSTRAKON_PLANS_ENABLED`, or the `BECOUNTED_` forms) BEFORE deploying this
  version. If it is forgotten, the guard refuses to start: the container restart-loops instead of silently lifting
  every limit, which is the intended fail-closed behaviour.

Prod: the repo's `docker/api/config.prod.yaml` and `docker/docker-compose.prod.yml` set `edition: saas` and
`plans.enabled: true` (compose: `BECOUNTED_EDITION=saas`, `BECOUNTED_PLANS_ENABLED=true`, legacy names kept for the
old-image rollback, an old image ignores unknown variables). The prod API mounts the config of the infra stack, not
the repo file: infra must set `edition: saas` (or `OSTRAKON_EDITION=saas`) there. Without it the instance would
start as a community one and lift every limit.

### Rate limits without plans

The per-account rate limits (`ReadRPM`, `WriteRPM`, `StatsRPM`, `IngestRPM`) come from the plan. With plans disabled
(the community default) none applies: an account can send as many reads, writes and ingested events as the server
takes. Only the per-IP limiter of the public routes remains. When the instance
is reachable beyond a trusted network, put a reverse proxy in front with its own rate limit (Caddy rate limit module,
Traefik, nginx `limit_req`, a cloud WAF). The self-host stack of `deploy/selfhost` does not add one.

### First account (bootstrap)

On an empty instance the first account created through `POST /auth/register` is the admin: it is stored with the
`admin` plan (the existing unlimited tier, the only admin notion the API has). Every other account is `free`. There is
no default account and no default password anywhere: migrations, compose files, seeds and docs create none.

- "Empty" means no account other than the reserved system account (nil UUID, plan `admin`) that migration 019 creates
  to own the Global Clicker trigger. That account has no usable credential (its hash and blind index are placeholders,
  it cannot log in).
- It is atomic. The check and the insert run in one transaction under a Postgres advisory lock
  (`pg_advisory_xact_lock`), so concurrent first registrations produce exactly one admin, whatever the number of API
  instances. The lock is only taken while no account exists.
- Risk window: an instance reachable before its first account exists can be claimed by whoever registers first.
  Create the first account before exposing the instance. Then set `signup.enabled: false` (`OSTRAKON_SIGNUP_ENABLED`,
  default `true`) and restart to close registrations: `POST /auth/register` answers `403 registration_disabled`. A
  closed instance cannot bootstrap, so leave it open until the admin exists.
- If every account is later deleted, the next registration is the admin again (the instance is empty again). This holds
  in `saas` too: the bootstrap does not look at the edition.
- Setting `signup.enabled: false` before the first account exists locks the instance (nobody can register, and a
  closed instance cannot bootstrap). Procedure: open, register the admin, set `OSTRAKON_SIGNUP_ENABLED=false`, restart.
  Undo it by setting `true` and restarting.
- Registration is open. On a fresh public instance, register your own account before exposing the port to anyone.
- `seed geo` is dev only: it refuses to run unless `OSTRAKON_ENV=dev`, and nothing in the images or compose files
  except `docker-compose.dev.yml` sets it. It creates events, never accounts.

### Automatic migrations

`database.auto_migrate` (default `true`, `OSTRAKON_DATABASE_AUTO_MIGRATE`): `serve` applies the pending migrations
before it reads the schema.

- Up to date schema: nothing to do (golang-migrate's "no change" is not an error). Safe to restart.
- Several instances starting together: golang-migrate holds a Postgres advisory lock while it migrates, the others
  wait, then find nothing to apply.
- Dirty schema (a migration failed half way): `serve` refuses to start with `database schema is dirty at version N`
  and the `migrate force` hint. Nothing is applied.
- The event id backfill guard of `migrate up` (BEC-202) applies: on an existing database that still needs
  `migrate backfill-event-ids`, `serve` stops with the same instruction instead of migrating.
- Prod implication: the Docker image entrypoint (`api/entrypoint.sh`) already runs `migrate up` before `serve`, so
  prod migrates automatically today and the new default changes nothing there. `docker/api/config.prod.yaml` sets
  `auto_migrate: false` so that `serve` itself keeps not migrating in prod, the entrypoint step stays the only one.
  Set it to `false` anywhere you want to run `ostrakon-api migrate up` yourself.
- The dev stack now migrates at start too (`make dev`), `make migrate-up-dev` stays valid.

### Prod impact of the generic mapping (BEC-322)

Before this change an env variable whose key has an underscore was silently ignored (the loader turned every `_` into
`.`, so `DATABASE_SSL_MODE` looked for `database.ssl.mode`). After it, such a variable takes effect. Reviewed files:
`docker/docker-compose.prod.yml`, `docker/api/config.prod.yaml`, `docker/docker-compose.dev.yml`,
`docker/docker-compose.yml`, `.env.example`, `.github/` (no API variable in the last three).

Variables set in `docker/docker-compose.prod.yml` (all `BECOUNTED_*`, still read as the legacy fallback):

| Variable | Value shape | Today effective | After | Behaviour change |
|----------|-------------|-----------------|-------|------------------|
| `BECOUNTED_DATABASE_SSL_MODE` | `disable` | ignored: `database.ssl_mode` of the mounted config, or the default `disable` | `disable`, forced over the config | Yes if the mounted config has another `ssl_mode` (e.g. `require`): the DB link would drop to no TLS. No if it is `disable` or absent. In this repo's `config.prod.yaml` the value is the literal text `${BECOUNTED_DATABASE_SSL_MODE:-disable}` (config.yaml is not shell-expanded), which is not a valid `sslmode`: the env now overrides it with `disable`. |
| `BECOUNTED_DATABASE_HOST`, `_PORT`, `_USER`, `_PASSWORD` (secret, from `POSTGRES_PASSWORD`), `_DATABASE` | `postgres`, `5432`, `${POSTGRES_USER:-becounted}`, secret, `${POSTGRES_DB:-becounted}` | already effective (single-word keys) | same | No |
| `BECOUNTED_REDIS_HOST`, `_PORT` | `redis`, `6379` | already effective | same | No |
| `BECOUNTED_AUTH_JWT_SECRET`, `BECOUNTED_AUTH_OSP_PEPPER` (secrets, from `JWT_SECRET`, `OSP_PEPPER`) | 32+ chars | already effective (BEC-321 and earlier explicit overrides) | same | No (empty is now ignored instead of applied, the compose forbids empty with `:?`) |
| `BECOUNTED_GEOIP_ENABLED`, `_DATABASE` | `true`, `/data/GeoLite2-City.mmdb` | already effective | same | No |
| `BECOUNTED_CORS_ORIGINS` | `${CORS_ORIGINS:-http://localhost}` | already effective | same | No |

Only one variable of the compose becomes effective: `BECOUNTED_DATABASE_SSL_MODE`. No other underscore key is set in
the compose, in `config.prod.yaml` comments or in the dev compose (`OSTRAKON_DATABASE_SSL_MODE=disable` matches the dev
config, no change). The yaml values are unchanged by this work and keep applying where no variable is set.

Other behaviour changes, all small:

- An empty `OSTRAKON_SERVER_TRUSTED_PROXIES`, `..._COOKIE_SECURE`, `..._COOKIE_DOMAIN` and the three secrets was already
  ignored; an empty value of any other key (e.g. `OSTRAKON_REDIS_PASSWORD=`) used to blank the config value and is now
  ignored too.
- `OSTRAKON_SERVER_PROXY_HEADER` is no longer trimmed.
- `COOKIE_SECURE` is parsed with `ParseBool`: `1`, `t`, `T`, `TRUE`, `true`, `True` mean true; `0`, `f`, `F`, `FALSE`,
  `false`, `False` mean false; anything else (`yes`, `on`, spaces) stops startup. `1` used to mean false and now means
  true: infra must check the real prod value before the release.
- `BECOUNTED_*` / `OSTRAKON_*` variables that match no key now log a warning: expect one in the prod log for each
  typo or leftover variable in the infra stack.

To confirm with infra before the release (the prod API mounts its own `config.yaml` from the infra stack, not the
repo's, and its container environment may carry more than the compose shows):

1. Which `database.ssl_mode` does the mounted prod `config.yaml` set? Is the DB link meant to be TLS? If it is not
   `disable`, either change the compose variable or drop it before the release.
2. Does the infra stack set other `BECOUNTED_*`/`OSTRAKON_*` variables (Komodo stack env, `.env`, overrides) with
   underscores (`SERVER_READ_TIMEOUT`, `DATABASE_MAX_OPEN_CONNS`, `AUTH_JWT_EXPIRY`, `SSE_*`, `COOKIE_SAME_SITE`...)? Each
   would become effective: list them with their values and compare with the mounted config.
3. Does it set a variable with a typo or one that is not a config key? It will now log a warning, which is the point.
4. Does anything set an empty `OSTRAKON_*`/`BECOUNTED_*` expecting it to blank a key from the config?

### JWT secret

`auth.jwt_secret` signs the access tokens. Set it with `OSTRAKON_AUTH_JWT_SECRET` (legacy
`BECOUNTED_AUTH_JWT_SECRET` still works and logs a deprecation warning; `OSTRAKON_` wins when both are set) or in the
config file. The environment wins over config.yaml. The value is never logged.

The API refuses to start when the secret is:

- empty;
- shorter than 32 bytes;
- a known placeholder (`change-me`, `changeme`, `secret`, `password`, the values shipped in the example files, the former dev stack value...);
- an unexpanded `${...}` reference. config.yaml is not shell-expanded, so `jwt_secret: "${JWT_SECRET}"` would be used
  literally.

The error names the key, never the value. Generate one with `openssl rand -base64 48`. The dev stack gets a random one from `make dev` (`docker/.env`, git-ignored, see above).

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
# Pool and identity: also settable in config.yaml (OSTRAKON_DATABASE_MAX_OPEN_CONNS, ..._MAX_IDLE_CONNS, ..._APPLICATION_NAME)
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

# Auth (JWT secret: OSTRAKON_AUTH_JWT_SECRET or config.yaml)
OSTRAKON_AUTH_OSP_PEPPER=your-secret-osp-pepper  # required; also settable in config.yaml as osp_pepper
#   Required by ALL entry points (serve, migrate, db) — startup fails closed if missing or <32 chars.
#   The OSP blind index is HMAC-SHA256 keyed by this pepper. Legacy SHA-256 indexes are lazily
#   re-keyed on each account's next successful login; an account that never logs in again keeps
#   the legacy index (the fallback path stays as long as any pre-migration account exists).
# Refresh reuse grace: auth.refresh_reuse_grace in config.yaml (default 10s, 0 disables). A replay of a
#   just-rotated refresh token inside the window gets an access token only (concurrent tabs);
#   outside it, reuse detection revokes the session. Env: OSTRAKON_AUTH_REFRESH_REUSE_GRACE.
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

`metrics.collect_interval` (default `5m`, minimum `10s`, config.yaml or `OSTRAKON_METRICS_COLLECT_INTERVAL`) sets how often the business gauges of `/metrics` are re-counted. See [Metrics](./features/metrics.md).

`sse.event_stream_max_rate` (default `100`, minimum `1`) caps, per connection, the events per second of a per-event stream (`?mode=events`). Above the cap events are dropped and counted (a `dropped` message tells the client), and a connection that stays over it for 30 s is closed. It does not apply to the default aggregated stream.

`retention.cleanup_interval` (default `1h`, minimum `1m`, config.yaml or `OSTRAKON_RETENTION_CLEANUP_INTERVAL`) sets how often the retention worker purges expired data: events, refresh tokens, sessions, and expired unused tenant and trigger invitations. Each run logs the number of deleted tenant invitations (count only). Several replicas can run it at once: the deletes are idempotent.

`stats.timeout` (default `10s`, minimum `1s`, env `OSTRAKON_STATS_TIMEOUT` or `stats.timeout` in config.yaml) bounds the query of `GET /triggers/:id/stats`, `GET /groups/:id/stats` and `GET /public/triggers/:id/stats`. Past it the query is cancelled, its pool connection is released, a `stats request timed out` warning is logged and the call answers `503` `stats_timeout`. `GET /stats`, `GET /public/stats` and the breakdown, schema and facets calls keep their own fixed 10 s bound.

## Web

| Variable | Default | Description |
|----------|---------|-------------|
| `VITE_API_BASE_URL` | `/api/v1` | API base URL (proxied by Caddy in prod) |

## Docker (root .env)

This is the `.env` of the repo's own compose files (dev and the hosted service). To self-host, use
[`deploy/selfhost`](../deploy/selfhost/README.md): its own `.env.example`, with `OSTRAKON_*` names.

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
- Behind another proxy (Traefik, a load balancer): list its address, e.g. `TRUSTED_PROXIES=192.0.2.10/32`, several entries as `TRUSTED_PROXIES="192.0.2.10/32 10.0.0.0/8"`. Caddy then takes the client IP from the `X-Forwarded-For` that proxy sends. Never list a range you do not control.
- Caddy always overwrites `X-Real-IP` and `X-Forwarded-For` towards the API with that client IP and strips `Cf-Connecting-Ip`.
- The API end is separate: it honours `X-Forwarded-For` only from the peers in `OSTRAKON_SERVER_TRUSTED_PROXIES` (above), which must contain Caddy (the `becounted-internal` subnet). Both ends must be set for the real client IP to reach the API.
- Without the Caddy end, behind a proxy every request looks like it comes from that proxy: per-IP rate limits and public quotas share one bucket, GeoIP resolves the proxy, and `_source_ip` is the proxy (INFRA-23, BEC-218).

The self-host stack (`deploy/selfhost`) mounts its own `Caddyfile` over this one: same redaction and proxying, the site
address from `SITE_ADDRESS` (`:80` or a domain for automatic HTTPS), no Prometheus listener and no `/bctl/` downloads.

Request metrics are served on port 9180 (`/metrics`, Caddy's own metrics, not the API's). The image only exposes 80 and 443: the port is reachable only if the deployment publishes it. The prod compose does not.

The prod compose passes `TRUSTED_PROXIES` through (`${TRUSTED_PROXIES:-}`). The official deployment is not switched to the image's Caddyfile by this change.

## Dev config

Dev config lives at `docker/api/config.yaml`. It has no `jwt_secret`: `make dev` generates a random one in the git-ignored `docker/.env` (`OSTRAKON_DEV_JWT_SECRET`), which `docker-compose.dev.yml` passes as `OSTRAKON_AUTH_JWT_SECRET`. Docker Compose files in `docker/`.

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

The project was renamed from BeCounted to Ostrakon. Everything below still works during the transition, so
an existing deployment keeps running with no change. Each fallback is meant to be removed later.

| What | New | Still accepted | Behaviour |
|------|-----|----------------|-----------|
| API env vars | `OSTRAKON_*` | `BECOUNTED_*` | Read as a fallback. Each one present logs `deprecated environment variable` (name only, never the value). `OSTRAKON_<NAME>` wins when both are set for the same name, and the legacy one is then logged as ignored. Applies to every variable, including `OSTRAKON_ENV`. |
| Docs build dir (web build) | `OSTRAKON_DOCS_DIR` | `BECOUNTED_DOCS_DIR` | Read as a fallback by `web/vite.config.ts`. |
| CLI config dir | `~/.config/ostra/` (`config.yaml`, `auth.json`) | `~/.config/bctl/` | A file missing from the new directory is read from the old one, with a one-time stderr message giving the `mv` command. Saving always writes to the new directory. |
| CLI binary | `ostra` | `bctl` | The release archive ships `bctl` (same binary). Run under that name it prints a deprecation notice on stderr. `install.sh` and `update` still fetch the `bctl_*` archives from the download site and install `bctl`, until the site is moved. |
| CLI env vars | `OSTRA_*` | `BCTL_*` | Read as a fallback. `OSTRA_<NAME>` wins when both are set and non-empty. Using a legacy one prints `ostra: warning: BCTL_<NAME> is deprecated, rename it to OSTRA_<NAME>` on stderr, once per variable and run. Applies to the variables `ostra` reads (`ENDPOINT`, `OUTPUT`, `API_KEY`, `API_KEY_FILE`, `TIMEOUT`, `CONNECT_TIMEOUT`, `NO_VERSION_CHECK`, `BASE_URL`). `install.sh` keeps `BCTL_VERSION`, `BCTL_INSTALL_DIR` and `BCTL_BASE_URL` until the download site moves. |
| JWT issuer | `ostrakon` | `becounted` | New tokens carry `iss: ostrakon`. Tokens signed before the rename (`iss: becounted`) stay valid until they expire, any other issuer is refused. |
| Client ID header | `X-Ostrakon-Client-Id` | `X-Becounted-Client-Id` | The API reads the new header first and the old one when the new one is absent. CORS allows both. |
| Prometheus metrics | `ostrakon_*` | | Renamed with no overlap: the `becounted_*` names are not emitted any more. Dashboards and alert rules must be updated, see [Metrics](./features/metrics.md). |
| `/health` | `"service":"ostrakon"` | | The `service` field changed from `becounted`. A check that matches the old value must be updated. |
| Web hidden login username | `ostrakon-user` | `becounted-user` | Only a password-manager hint, see the note below. |
| Container images | `registry.example.com/ostrakon-{api,web}` | `registry.example.com/becounted-{api,web}` | CI and release push both names (including `:prod`). The prod compose and `deploy.yml` still pull the old names, the only ones that exist for older versions. |

Web login form: the hidden `username` field (`autoComplete="username"`) is a constant that only gives password
managers a username to pair with the OSP. It changed from `becounted-user` to `ostrakon-user`. An OSP saved by a
manager under `becounted-user` is stored against the old value, so a manager that matches on (site, username)
will not see the new submission as the same login and may offer to save it again. How each manager reacts was not
tested.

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
- Browser storage keys (`bc-auth`, `bc-theme`...): they never carried the old name, so sessions and
  preferences survive unchanged.
- Old migrations (comments mention `ostrakon-api migrate`, now `ostrakon-api migrate`) and the CHANGELOG history.
