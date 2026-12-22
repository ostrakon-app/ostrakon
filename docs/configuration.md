# Configuration

## API (config.yaml)

Copy `api/config.yaml.example` → `api/config.yaml`. Override with `OSTRAKON_*` env vars.

### Environment variables

Every config key can be set from the environment. The name is the key path, uppercased, with `.` replaced by `_`:
`database.ssl_mode` is `OSTRAKON_DATABASE_SSL_MODE`, `server.read_timeout` is `OSTRAKON_SERVER_READ_TIMEOUT`. The name
comes from the real key (by reflection over the config struct in `api/internal/config`), not from a `_` to `.` replace,
so keys with underscores work. [Reference table of all keys](#config-key-reference) below.

- Precedence: a non-empty `OSTRAKON_*` variable, then `config.yaml`, then the default.
- Values: durations as `7s`, `15m`, `168h`; booleans as `true`/`false`/`1`/`0`; lists comma-separated without
  spaces (`10.0.0.0/8,172.16.0.0/12`, no trimming); integers in decimal. A value that does not parse fails startup.
- An empty value counts as unset (a compose `${VAR:-}` passes one), so it never blanks a key from `config.yaml`.
  The one exception is `server.proxy_header`: set to empty, it disables the header.
- Two different keys could give the same name (`a.b_c` and `a_b.c` both give `A_B_C`). A test fails when that happens,
  so a name always resolves to exactly one key. A test also fails when a config field has no env var: add a field with
  a `koanf` tag and it gets one, add one without a tag or of an unsupported type (`map`, nested slice...) and the build
  of the table fails.
- Unknown variable: any `OSTRAKON_*` variable that is neither in the table nor allowlisted logs
  `unknown environment variable ignored` at startup (name only, never the value) and is otherwise ignored. It never
  stops the API. Allowlist (carry the prefix, not config keys): `ENV` (guard of the dev-only seed commands, read by the
  API) and `DOCS_DIR` (web build only). The CLI `OSTRA_*` variables are read by `ostra`, not by the API. Add to `nonConfigEnv` in
  `api/internal/config/envkeys.go` when a new non-config variable appears.
- A variable without the `OSTRAKON_` prefix is never read and never warned about.
- No key is handled by hand any more: `OSTRAKON_SERVER_TRUSTED_PROXIES`, `..._PROXY_HEADER`, `..._COOKIE_SECURE`,
  `..._COOKIE_DOMAIN`, `..._AUTH_JWT_SECRET` and `..._SERVER_METRICS_SECRET` go through the same
  generic mapping (their dedicated code was removed).

### Config key reference

Generated from the config struct. `make` does not regenerate it: after changing `api/internal/config/config.go` run

```bash
cd api && go test ./internal/config -run TestConfigurationDocKeyTable -update
```

`make test` fails (`TestConfigurationDocKeyTable`) when the table is stale. Secrets have no default (empty).

<!-- config-keys:start -->
| Key | Env var | Type | Default |
|-----|---------|------|---------|
| `edition` | `OSTRAKON_EDITION` | string | `community` |
| `plans.enabled` | `OSTRAKON_PLANS_ENABLED` | boolean | (empty) |
| `signup.enabled` | `OSTRAKON_SIGNUP_ENABLED` | boolean | `true` |
| `public_triggers.enabled` | `OSTRAKON_PUBLIC_TRIGGERS_ENABLED` | boolean | (empty) |
| `server.host` | `OSTRAKON_SERVER_HOST` | string | `0.0.0.0` |
| `server.port` | `OSTRAKON_SERVER_PORT` | integer | `3000` |
| `server.read_timeout` | `OSTRAKON_SERVER_READ_TIMEOUT` | duration | `5s` |
| `server.write_timeout` | `OSTRAKON_SERVER_WRITE_TIMEOUT` | duration | `10s` |
| `server.shutdown_timeout` | `OSTRAKON_SERVER_SHUTDOWN_TIMEOUT` | duration | `30s` |
| `server.swagger_host` | `OSTRAKON_SERVER_SWAGGER_HOST` | string | `localhost:3000` |
| `server.metrics_secret` | `OSTRAKON_SERVER_METRICS_SECRET` | string | (empty) |
| `server.trusted_proxies` | `OSTRAKON_SERVER_TRUSTED_PROXIES` | string list | `127.0.0.1,::1` |
| `server.proxy_header` | `OSTRAKON_SERVER_PROXY_HEADER` | string | `X-Forwarded-For` |
| `database.host` | `OSTRAKON_DATABASE_HOST` | string | `localhost` |
| `database.port` | `OSTRAKON_DATABASE_PORT` | integer | `5432` |
| `database.user` | `OSTRAKON_DATABASE_USER` | string | `ostrakon` |
| `database.password` | `OSTRAKON_DATABASE_PASSWORD` | string | (empty) |
| `database.database` | `OSTRAKON_DATABASE_DATABASE` | string | `ostrakon` |
| `database.ssl_mode` | `OSTRAKON_DATABASE_SSL_MODE` | string | `disable` |
| `database.max_open_conns` | `OSTRAKON_DATABASE_MAX_OPEN_CONNS` | integer | `10` |
| `database.max_idle_conns` | `OSTRAKON_DATABASE_MAX_IDLE_CONNS` | integer | `10` |
| `database.conn_max_lifetime` | `OSTRAKON_DATABASE_CONN_MAX_LIFETIME` | duration | `5m0s` |
| `database.auto_migrate` | `OSTRAKON_DATABASE_AUTO_MIGRATE` | boolean | `true` |
| `database.application_name` | `OSTRAKON_DATABASE_APPLICATION_NAME` | string | (empty) |
| `redis.host` | `OSTRAKON_REDIS_HOST` | string | `localhost` |
| `redis.port` | `OSTRAKON_REDIS_PORT` | integer | `6379` |
| `redis.password` | `OSTRAKON_REDIS_PASSWORD` | string | (empty) |
| `redis.db` | `OSTRAKON_REDIS_DB` | integer | `0` |
| `auth.jwt_secret` | `OSTRAKON_AUTH_JWT_SECRET` | string | (empty) |
| `auth.jwt_expiry` | `OSTRAKON_AUTH_JWT_EXPIRY` | duration | `15m0s` |
| `auth.refresh_expiry` | `OSTRAKON_AUTH_REFRESH_EXPIRY` | duration | `168h0m0s` |
| `auth.refresh_reuse_grace` | `OSTRAKON_AUTH_REFRESH_REUSE_GRACE` | duration | `10s` |
| `auth.argon_memory` | `OSTRAKON_AUTH_ARGON_MEMORY` | integer | `65536` |
| `auth.argon_iterations` | `OSTRAKON_AUTH_ARGON_ITERATIONS` | integer | `3` |
| `auth.argon_parallelism` | `OSTRAKON_AUTH_ARGON_PARALLELISM` | integer | `2` |
| `auth.argon_salt_length` | `OSTRAKON_AUTH_ARGON_SALT_LENGTH` | integer | `16` |
| `auth.argon_key_length` | `OSTRAKON_AUTH_ARGON_KEY_LENGTH` | integer | `32` |
| `auth.oidc.providers` | `OSTRAKON_AUTH_OIDC_PROVIDERS` | string list | (empty) |
| `auth.oidc.redirect_base_url` | `OSTRAKON_AUTH_OIDC_REDIRECT_BASE_URL` | string | (empty) |
| `buffer.size` | `OSTRAKON_BUFFER_SIZE` | integer | `10000` |
| `buffer.batch_size` | `OSTRAKON_BUFFER_BATCH_SIZE` | integer | `500` |
| `buffer.flush_interval` | `OSTRAKON_BUFFER_FLUSH_INTERVAL` | duration | `1s` |
| `buffer.workers` | `OSTRAKON_BUFFER_WORKERS` | integer | `4` |
| `geoip.enabled` | `OSTRAKON_GEOIP_ENABLED` | boolean | `false` |
| `geoip.database` | `OSTRAKON_GEOIP_DATABASE` | string | (empty) |
| `sse.enabled` | `OSTRAKON_SSE_ENABLED` | boolean | `true` |
| `sse.max_clients` | `OSTRAKON_SSE_MAX_CLIENTS` | integer | `50000` |
| `sse.max_clients_per_user` | `OSTRAKON_SSE_MAX_CLIENTS_PER_USER` | integer | `10` |
| `sse.heartbeat_interval` | `OSTRAKON_SSE_HEARTBEAT_INTERVAL` | duration | `30s` |
| `sse.client_buffer_size` | `OSTRAKON_SSE_CLIENT_BUFFER_SIZE` | integer | `1000` |
| `sse.batch_size` | `OSTRAKON_SSE_BATCH_SIZE` | integer | `100` |
| `sse.batch_delay` | `OSTRAKON_SSE_BATCH_DELAY` | duration | `10ms` |
| `sse.event_stream_max_rate` | `OSTRAKON_SSE_EVENT_STREAM_MAX_RATE` | integer | `100` |
| `cors.origins` | `OSTRAKON_CORS_ORIGINS` | string | `http://localhost:3000,http://127.0.0.1:3000` |
| `cookie.name` | `OSTRAKON_COOKIE_NAME` | string | `os_refresh` |
| `cookie.domain` | `OSTRAKON_COOKIE_DOMAIN` | string | (empty) |
| `cookie.secure` | `OSTRAKON_COOKIE_SECURE` | boolean | `true` |
| `cookie.same_site` | `OSTRAKON_COOKIE_SAME_SITE` | string | `lax` |
| `cookie.path` | `OSTRAKON_COOKIE_PATH` | string | `/api/v1/auth` |
| `log.level` | `OSTRAKON_LOG_LEVEL` | string | `info` |
| `metrics.collect_interval` | `OSTRAKON_METRICS_COLLECT_INTERVAL` | duration | `5m0s` |
| `retention.cleanup_interval` | `OSTRAKON_RETENTION_CLEANUP_INTERVAL` | duration | `1h0m0s` |
| `stats.timeout` | `OSTRAKON_STATS_TIMEOUT` | duration | `10s` |
<!-- config-keys:end -->

### Edition and plans (BEC-316)

One binary serves the `saas` and `community` editions. Only the configuration tells them apart. Semantics, the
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
- Env vars: `OSTRAKON_EDITION`, `OSTRAKON_PLANS_ENABLED` (same rules as every other key).
- `public_triggers.enabled` (`OSTRAKON_PUBLIC_TRIGGERS_ENABLED`) is a tri-state `*bool` too and follows the edition the
  same way, independently of `plans.enabled`: unset is off for `community`, on for `saas`. See
  [Public triggers](#public-triggers) below.
- The effective value is logged at startup (`edition`, `plans.enabled`) and returned by `GET /api/v1/system/info`.
- A community instance has no crippled feature: the same code runs, the plan limits and quotas are simply not applied.

- Whenever plans end up disabled (community, or saas with an explicit `plans.enabled: false`), startup logs one WARN
  line: `plans are disabled: no plan limits and no quotas are applied ...`.
- Startup guard: with plans disabled, the API refuses to start when the database holds an account or an
  organization (tenant) on a paid plan (`premium`, `enterprise`; a tenant counts whatever its owner's plan is; `free`,
  `admin` and the reserved system account do not count, so the bootstrap admin never blocks its own instance). Each
  check is one bounded `EXISTS` query, on `accounts.plan` then on `tenants.plan`. The check runs after the migrations, so it passes on a brand new database. The error is
  `refusing to start: plans are disabled but the database has accounts on a paid plan; set edition: saas
  (OSTRAKON_EDITION) or plans.enabled: true (OSTRAKON_PLANS_ENABLED)` and names no account. It fails closed: if the
  check itself cannot query the database, startup stops too. There is no bypass flag: fix the configuration.
- Release prerequisite (hosted instance): infra must set `edition: saas` and `plans.enabled: true` in the mounted prod
  `config.yaml` (or `OSTRAKON_EDITION` / `OSTRAKON_PLANS_ENABLED`) BEFORE deploying this
  version. If it is forgotten, the guard refuses to start: the container restart-loops instead of silently lifting
  every limit, which is the intended fail-closed behaviour.

The hosted instance sets `edition: saas` and `plans.enabled: true` in its own configuration (or
`OSTRAKON_EDITION=saas`, `OSTRAKON_PLANS_ENABLED=true`). Without it the instance would start as a community one and
lift every limit.

### Public triggers

`public_triggers.enabled` (`OSTRAKON_PUBLIC_TRIGGERS_ENABLED`, `true`, `false` or unset) switches the public triggers
of the instance. Unset follows the edition: off for `community`, on for `saas`. An explicit value always wins.

With the switch off:

- every `/api/v1/public/*` route answers `404 not_found` (list, detail, stats, events, metadata, geo, ingestion by id
  and by slug, the public SSE streams), before the per-IP limiter;
- `visibility=public` is refused with `403 public_triggers_disabled` on `POST /triggers` and when
  `PATCH /triggers/:id` switches a trigger to public. A trigger that is already public stays editable, and can be made
  private;
- turning `allow_public_events` on is refused with the same `403 public_triggers_disabled`: `true` on create, and a
  change from off to on on update. A trigger that already has it on stays editable, and `allow_public_events=false`
  always passes;
- no data is migrated: triggers already `public` in the database are kept, but they read as private. Another signed-in
  account gets no read or stats access through `/triggers/:id` and its sub-routes, or through the scoped routes
  (`/events/breakdown`, `/events/schema`, `/events/facets`, scoped stats and metadata). Owners, organization members and
  grantees keep their access. Turning the switch back on makes them public again.

Upgrade note: a community instance with public triggers must set `OSTRAKON_PUBLIC_TRIGGERS_ENABLED=true` to keep
them. Otherwise they read as private (`404` on `/public/*`), no data is removed, and turning it back on restores them.
At startup the API logs a warning (with the count of public triggers) when the switch is off and some exist.

The effective value is logged at startup and returned, with the edition and the signup switch, by the unauthenticated
`GET /api/v1/system/features` (`{"edition", "public_triggers", "signup"}`).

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
- The Docker image entrypoint (`api/entrypoint.sh`) already runs `migrate up` before `serve`, so a deployment that
  uses it migrates automatically and the new default changes nothing there. Set `auto_migrate: false` anywhere you
  want `serve` itself not to migrate (the entrypoint step stays the only one) or to run `ostrakon-api migrate up`
  yourself.
- The dev stack now migrates at start too (`make dev`), `make migrate-up-dev` stays valid.

### Impact of the generic mapping (BEC-322)

Before this change an env variable whose key has an underscore was silently ignored (the loader turned every `_` into
`.`, so `DATABASE_SSL_MODE` looked for `database.ssl.mode`). After it, such a variable takes effect, forced over the
config file: check the environment of an existing deployment for underscore keys such as `DATABASE_SSL_MODE`,
`SERVER_READ_TIMEOUT`, `AUTH_JWT_EXPIRY` or `SSE_*` before upgrading.

Other behaviour changes, all small:

- An empty `OSTRAKON_SERVER_TRUSTED_PROXIES`, `..._COOKIE_SECURE`, `..._COOKIE_DOMAIN` and the three secrets was already
  ignored; an empty value of any other key (e.g. `OSTRAKON_REDIS_PASSWORD=`) used to blank the config value and is now
  ignored too.
- `OSTRAKON_SERVER_PROXY_HEADER` is no longer trimmed.
- `COOKIE_SECURE` is parsed with `ParseBool`: `1`, `t`, `T`, `TRUE`, `true`, `True` mean true; `0`, `f`, `F`, `FALSE`,
  `false`, `False` mean false; anything else (`yes`, `on`, spaces) stops startup. `1` used to mean false and now means
  true: check the real value of an existing deployment before upgrading.
- `OSTRAKON_*` variables that match no key now log a warning: expect one in the log for each
  typo or leftover variable.


### JWT secret

`auth.jwt_secret` signs the access tokens. Set it with `OSTRAKON_AUTH_JWT_SECRET` or in the
config file. The environment wins over config.yaml. The value is never logged.

The API refuses to start when the secret is:

- empty;
- shorter than 32 bytes;
- a known placeholder (`change-me`, `changeme`, `secret`, `password`, the values shipped in the example files, the former dev stack value...);
- an unexpanded `${...}` reference. config.yaml is not shell-expanded, so `jwt_secret: "${JWT_SECRET}"` would be used
  literally.

The error names the key, never the value. Generate one with `openssl rand -base64 48`. The dev stack gets a random one from `make dev` (`docker/.env`, git-ignored, see above).

The secret comes from the environment or from the mounted config, never from the repo. Changing it invalidates every
session (access tokens, 15m, and refresh tokens, 168h): announce it before doing it.

### OIDC login

Ostrakon logs users in through any OpenID Connect provider (Authelia, Authentik, Keycloak, Google...).
It is off until `OSTRAKON_AUTH_OIDC_PROVIDERS` is set. An instance without it behaves as before.

| Variable | Role |
|----------|------|
| `OSTRAKON_AUTH_OIDC_PROVIDERS` | Comma-separated provider ids, each matching `[a-z0-9]{1,32}` |
| `OSTRAKON_AUTH_OIDC_REDIRECT_BASE_URL` | Plain origin of the instance (`https://ostrakon.example.com`): no path, no trailing slash, no `#`. The web app uses hash routes, the API appends `/#/<route>` itself when it sends the browser back. `https` outside `OSTRAKON_ENV=dev` |
| `OSTRAKON_AUTH_OIDC_<ID>_ISSUER` | Issuer URL of the provider (discovery is read at `<issuer>/.well-known/openid-configuration`) |
| `OSTRAKON_AUTH_OIDC_<ID>_CLIENT_ID` | Client id registered at the provider |
| `OSTRAKON_AUTH_OIDC_<ID>_CLIENT_SECRET` | Client secret. Never logged |
| `OSTRAKON_AUTH_OIDC_<ID>_NAME` | Label of the button. Defaults to the id |
| `OSTRAKON_AUTH_OIDC_<ID>_ALLOW_SIGNUP` | `true` lets a new user create an account through this provider. Default `false` |

`<ID>` is the provider id in upper case. A missing required value stops the startup with one error per problem.

Rules:

- Register `<redirect_base_url>/api/v1/auth/oidc/<id>/callback` as the redirect URI at the provider.
  Serve the instance on the `redirect_base_url` host: the flow cookies are set on that host.
- Provider ids must never change. An identity is stored under the id and the issuer; renaming an id
  unlinks every user of that provider. An issuer that differs from the stored one is refused.
- Redis is required. Without it the instance starts, logs a warning and shows no SSO button.
- `cookie.same_site: strict` is refused when providers are set: the provider callback is a cross-site
  navigation and a strict cookie never reaches it.
- Signup through a provider needs both `OSTRAKON_SIGNUP_ENABLED=true` and `ALLOW_SIGNUP=true`. It never
  creates the first account of an empty instance. Create the owner with a password, or with
  `ostrakon-api set-credentials`, first.
- Accounts are never matched by email. A provider email that an existing account already uses gives
  the generic `registration_conflict` (the redirect does not name the email). If you already have an
  account, log in with its password and link the provider from Settings > Security.
- An account without a password confirms linking, unlinking, setting a first password and account deletion
  with a fresh login at one of its linked providers (step-up, valid 5 minutes).
- Logging out of Ostrakon does not log out of the provider.

```bash
OSTRAKON_AUTH_OIDC_PROVIDERS=authelia
OSTRAKON_AUTH_OIDC_REDIRECT_BASE_URL=https://ostrakon.example.com
OSTRAKON_AUTH_OIDC_AUTHELIA_ISSUER=https://auth.example.com
OSTRAKON_AUTH_OIDC_AUTHELIA_CLIENT_ID=ostrakon
OSTRAKON_AUTH_OIDC_AUTHELIA_CLIENT_SECRET=<secret>
OSTRAKON_AUTH_OIDC_AUTHELIA_NAME=Authelia
OSTRAKON_AUTH_OIDC_AUTHELIA_ALLOW_SIGNUP=false
```

The dev stack ships a Keycloak profile: `cp docker/oidc.env.example docker/oidc.env`, add `127.0.0.1 keycloak` to
`/etc/hosts`, then start it with `--profile oidc` (see the comment in `docker/docker-compose.dev.yml`). The test user
is `alice` / `alice-dev-pw`. In the self-host stack, the per-provider variables need a line each in the `environment:`
of the `api` service (see `deploy/selfhost/README.md`).

```bash
# Server
OSTRAKON_SERVER_HOST=0.0.0.0
OSTRAKON_SERVER_PORT=3000
OSTRAKON_SERVER_TRUSTED_PROXIES=127.0.0.1,::1    # comma-separated CIDRs
OSTRAKON_SERVER_PROXY_HEADER=X-Forwarded-For         # header carrying the client IP; empty = disabled

# Database
OSTRAKON_DATABASE_HOST=localhost
OSTRAKON_DATABASE_PORT=5432
OSTRAKON_DATABASE_USER=ostrakon
OSTRAKON_DATABASE_PASSWORD=ostrakon
OSTRAKON_DATABASE_DATABASE=ostrakon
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
#   In Docker prod set trusted_proxies to the ostrakon-internal subnet only, never 0.0.0.0/0: a too
#   broad list lets any host in range spoof its IP. The proxy must overwrite, not append, the header.
#   This feeds _source_ip, GeoIP, per-IP rate limits, public quotas, sessions and login events.

# Auth (JWT secret: OSTRAKON_AUTH_JWT_SECRET or config.yaml)
# Refresh reuse grace: auth.refresh_reuse_grace in config.yaml (default 10s, 0 disables). A replay of a
#   just-rotated refresh token inside the window gets an access token only (concurrent tabs);
#   outside it, reuse detection revokes the session. Env: OSTRAKON_AUTH_REFRESH_REUSE_GRACE.
OSTRAKON_COOKIE_NAME=os_refresh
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

This is the `.env` of the repo's own compose files (dev). To self-host, use
[`deploy/selfhost`](../deploy/selfhost/README.md): its own `.env.example`, with `OSTRAKON_*` names.

Copy `.env.example` → `.env`:

```bash
POSTGRES_USER=ostrakon
POSTGRES_PASSWORD=ostrakon
POSTGRES_DB=ostrakon
JWT_SECRET=your-secret-key-at-least-32-chars
DOMAIN=example.com
```

## API image entrypoint

`api/entrypoint.sh` (the image `ENTRYPOINT`) runs `ostrakon-api config check` first, so an invalid
configuration (placeholder JWT secret, bad value) exits at once with the real message. It then waits
for the database, runs `migrate up`, and starts `serve`. These variables are read by the script, not
by the API (no unknown-variable warning):

| Variable | Default | Description |
|----------|---------|-------------|
| `OSTRAKON_DB_WAIT_TIMEOUT` | `60` | Seconds to wait for the database. On expiry the container exits 1 with `database not reachable after Ns: <last connection error>` (no password, no DSN) |
| `OSTRAKON_DB_WAIT_INTERVAL` | `2` | Seconds between two attempts |
| `OSTRAKON_API_BIN` | `./ostrakon-api` | Binary the script runs (used by `scripts/test-entrypoint.sh` to inject a fake one) |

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
- The API end is separate: it honours `X-Forwarded-For` only from the peers in `OSTRAKON_SERVER_TRUSTED_PROXIES` (above), which must contain Caddy (the `ostrakon-internal` subnet). Both ends must be set for the real client IP to reach the API.
- Without the Caddy end, behind a proxy every request looks like it comes from that proxy: per-IP rate limits and public quotas share one bucket, GeoIP resolves the proxy, and `_source_ip` is the proxy (INFRA-23, BEC-218).

The self-host stack (`deploy/selfhost`) mounts its own `Caddyfile` over this one: same redaction and proxying, the site
address from `SITE_ADDRESS` (`:80` or a domain for automatic HTTPS), an optional `ACME_EMAIL` (contact address for the
certificate authority, `OSTRAKON_ACME_EMAIL` in its `.env`), a loopback-only listener on `127.0.0.1:8081` (`/healthz`, not
published) that the `web` healthcheck probes, and no Prometheus listener.

Request metrics are served on port 9180 (`/metrics`, Caddy's own metrics, not the API's). The image only exposes 80 and 443: the port is reachable only if the deployment publishes it.

## Dev config

Dev config lives at `docker/api/config.yaml`. It has no `jwt_secret`: `make dev` generates a random one in the git-ignored `docker/.env` (`OSTRAKON_DEV_JWT_SECRET`), which `docker-compose.dev.yml` passes as `OSTRAKON_AUTH_JWT_SECRET`. Docker Compose files in `docker/`.

The dev database, user and password, containers, network and volumes are all named `ostrakon`. A dev stack created under another name keeps its old volumes: run `make dev-clean` once to drop them, then `make dev`.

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

Find the account by its UUID, username, or email. Use a psql session on the database, not the API.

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

## CLI transition (`bctl`)

The CLI is `ostra`. The old `bctl` name still works during the transition and is meant to be removed later.

| What | Current | Still accepted | Behaviour |
|------|---------|----------------|-----------|
| CLI config dir | `~/.config/ostra/` (`config.yaml`, `auth.json`) | `~/.config/bctl/` | A file missing from the new directory is read from the old one, with a one-time stderr message giving the `mv` command. Saving always writes to the new directory. |
| CLI binary | `ostra` | `bctl` | The release archives of [ostrakon-app/ostra](https://github.com/ostrakon-app/ostra) ship `ostra` only. A copy still named `bctl` prints a deprecation notice on stderr. |
| Install script variables | `OSTRA_VERSION`, `OSTRA_INSTALL_DIR`, `OSTRA_BASE_URL` | `BCTL_VERSION`, `BCTL_INSTALL_DIR`, `BCTL_BASE_URL` | Read by the `install.sh` of the ostra repo, the `BCTL_*` ones as a fallback. `ostra` itself reads `OSTRA_*` variables only. |

CLI file resolution is per file, and writes go where the file was read. While `~/.config/ostra/<file>` is missing
and `~/.config/bctl/<file>` exists, that legacy file is read and also written back (config edits, `auth login`,
token refresh), so the migration is never forced: move the files yourself with the `mv` command printed on stderr.
Mixed states work: `config.yaml` in `ostra/` with `auth.json` still in `bctl/`. `config set` is the one exception,
it saves `config.yaml` to `ostra/`.

Browser storage keys moved from the `bc-` prefix to `os-` (`os-auth`, `os-language`, `os-date-format`, `os-workspace`, `os-notification-preferences`, `os-theme`). Each old `bc-*` value is read once on first load, copied to the new key and removed, so sessions and preferences survive.

The refresh cookie default changed from `bc_refresh` to `os_refresh` (`cookie.name`). The old cookie is not read: each browser signs in once more after the upgrade. Logout also expires a leftover `bc_refresh`. A `cookie.name` you set yourself is unchanged.
