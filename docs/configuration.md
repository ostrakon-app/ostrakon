# Configuration

## API (config.yaml)

Copy `api/config.yaml.example` → `api/config.yaml`. Override with `BECOUNTED_*` env vars.

Only single-word field names and manually handled vars are supported via env.
Fields with underscores (e.g. `jwt_secret`, `ssl_mode`) must be set in config.yaml.
Exceptions handled manually: `BECOUNTED_SERVER_TRUSTED_PROXIES`, `BECOUNTED_SERVER_PROXY_HEADER`, `BECOUNTED_COOKIE_SECURE`,
`BECOUNTED_COOKIE_DOMAIN`, and `BECOUNTED_AUTH_OSP_PEPPER`.

```bash
# Server
BECOUNTED_SERVER_HOST=0.0.0.0
BECOUNTED_SERVER_PORT=3000
BECOUNTED_SERVER_TRUSTED_PROXIES=127.0.0.1,::1    # comma-separated CIDRs
BECOUNTED_SERVER_PROXY_HEADER=X-Forwarded-For         # header carrying the client IP; empty = disabled

# Database
BECOUNTED_DATABASE_HOST=localhost
BECOUNTED_DATABASE_PORT=5432
BECOUNTED_DATABASE_USER=becounted
BECOUNTED_DATABASE_PASSWORD=becounted
BECOUNTED_DATABASE_DATABASE=becounted

# Redis (optional, falls back to in-memory)
BECOUNTED_REDIS_HOST=localhost
BECOUNTED_REDIS_PORT=6379
BECOUNTED_REDIS_PASSWORD=
BECOUNTED_REDIS_DB=0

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
BECOUNTED_AUTH_OSP_PEPPER=your-secret-osp-pepper  # required; also settable in config.yaml as osp_pepper
#   Required by ALL entry points (serve, migrate, db) — startup fails closed if missing or <32 chars.
#   The OSP blind index is HMAC-SHA256 keyed by this pepper. Legacy SHA-256 indexes are lazily
#   re-keyed on each account's next successful login; an account that never logs in again keeps
#   the legacy index (the fallback path stays as long as any pre-migration account exists).
# Refresh reuse grace: auth.refresh_reuse_grace in config.yaml (default 10s, 0 disables). A replay of a
#   just-rotated refresh token inside the window gets an access token only (concurrent tabs);
#   outside it, reuse detection revokes the session. Multi-word key: not settable via env.
BECOUNTED_COOKIE_NAME=bc_refresh
BECOUNTED_COOKIE_DOMAIN=
BECOUNTED_COOKIE_SECURE=false
BECOUNTED_COOKIE_PATH=/api/v1/auth

# SSE
BECOUNTED_SSE_ENABLED=true

# CORS
BECOUNTED_CORS_ORIGINS=http://localhost:3000,http://127.0.0.1:3000

# GeoIP
BECOUNTED_GEOIP_ENABLED=false

# Logging
BECOUNTED_LOG_LEVEL=info
```

See `api/config.yaml.example` for full reference with comments.

`metrics.collect_interval` (default `5m`, minimum `10s`, config.yaml only) sets how often the business gauges of `/metrics` are re-counted. See [Metrics](./features/metrics.md).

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

## Dev config

Dev config lives at `docker/api/config.yaml`. Docker Compose files in `docker/`.

## Dev seed

`make seed-geo ARGS="--account <uuid> --count 500"` (or `--trigger <id|public slug>`) inserts geolocated events (`_geo_*` metadata, ~30 countries, last 30 days) so the GeoMap has data; dev stack only (`BECOUNTED_ENV=dev`), re-run to add more.
