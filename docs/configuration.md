# Configuration

## API (config.yaml)

Copy `api/config.yaml.example` → `api/config.yaml`. Override with `BECOUNTED_*` env vars.

```bash
# Server
BECOUNTED_SERVER_HOST=0.0.0.0
BECOUNTED_SERVER_PORT=3000

# Database
BECOUNTED_DATABASE_HOST=localhost
BECOUNTED_DATABASE_PORT=5432
BECOUNTED_DATABASE_USER=becounted
BECOUNTED_DATABASE_PASSWORD=becounted
BECOUNTED_DATABASE_DATABASE=becounted
BECOUNTED_DATABASE_SSL_MODE=disable

# Redis (optional, falls back to in-memory)
BECOUNTED_REDIS_HOST=localhost
BECOUNTED_REDIS_PORT=6379

# Auth
BECOUNTED_AUTH_JWT_SECRET=your-secret-key-at-least-32-chars
BECOUNTED_AUTH_JWT_EXPIRY=15m
BECOUNTED_AUTH_REFRESH_EXPIRY=168h

# SSE
BECOUNTED_SSE_ENABLED=true
BECOUNTED_SSE_MAX_CLIENTS=50000
```

See `api/config.yaml.example` for full reference with comments.

## Web

| Variable | Default | Description |
|----------|---------|-------------|
| `VITE_API_BASE_URL` | `/api/v1` | API base URL (proxied by Caddy in prod) |

## Docker (root .env)

Copy `.env.example` → `.env`:

```bash
DATABASE_USER=becounted
DATABASE_PASSWORD=becounted
DATABASE_DATABASE=becounted
JWT_SECRET=your-secret-key-at-least-32-chars
DOMAIN=example.com
```

## Dev config

Dev config lives at `docker/api/config.yaml`. Docker Compose dev override: `docker-compose.dev.yml`.
