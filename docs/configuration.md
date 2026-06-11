# Configuration

## API (config.yaml)

Copy `api/config.yaml.example` → `api/config.yaml`. Override with `BECOUNTED_*` env vars.

Only single-word field names and manually handled vars are supported via env.
Fields with underscores (e.g. `jwt_secret`, `ssl_mode`) must be set in config.yaml.

```bash
# Server
BECOUNTED_SERVER_HOST=0.0.0.0
BECOUNTED_SERVER_PORT=3000
BECOUNTED_SERVER_TRUSTED_PROXIES=127.0.0.1,::1    # comma-separated CIDRs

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

# Auth (set JWT secret in config.yaml — only single-word fields work via env)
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
DOMAIN=example.com
```

## Dev config

Dev config lives at `docker/api/config.yaml`. Docker Compose files in `docker/`.
