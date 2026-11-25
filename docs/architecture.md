# Architecture

## Project Structure

```
ostrakon/
├── api/          # Go backend (Fiber, PostgreSQL/TimescaleDB, Redis)
├── web/          # React/TypeScript frontend (Vite, React Query, Zustand)
├── docker/       # Configs and DB init scripts
├── docs/         # ← you are here
└── Makefile      # Orchestration for dev/prod
```

## Stack

| Component | Tech |
|-----------|------|
| Backend | Go, Fiber, PostgreSQL 16 + TimescaleDB, Redis 7 |
| Frontend | React/TypeScript, Vite, React Query (TanStack), Zustand |
| Web server + proxy (prod) | Caddy (TLS + CloudFlare), in the web image |
| Dev hot-reload | Air (Go), Vite HMR (web) |
| Docs | Swaggo (OpenAPI 2.0), served at `/swagger/` |

## API — Hexagonal Architecture

```
api/cmd/api/      → CLI (Cobra): serve, migrate, db, seed (dev only), audit subcommands
api/cmd/ostra/     → ostra, the terminal client of the API (logic in internal/cli)
internal/
  core/
    domain/       → Entities (Trigger, Event, Account, Tenant, Scope, Permission…)
    port/         → Repository interfaces
    service/      → Business logic (auth, trigger, event, permission, tenant…)
  adapter/
    api/          → HTTP layer: router.go, handler/, middleware/, dto/
    sse/          → Server-Sent Events (multi-instance via Redis pub/sub)
    storage/
      postgres/   → Repository implementations
      redis/      → Cache + rate limiting
    worker/       → Background: ingest.go (event buffering), retention.go (cleanup), account_purge.go (erases accounts whose deletion was requested), metrics_collector.go (business gauges)
  config/         → Koanf loader (YAML + OSTRAKON_* env vars)
  telemetry/      → Prometheus metrics (/metrics endpoint)
migrations/       → golang-migrate SQL files (up/down pairs)
```

**Key flow:** `serve.go` wires repos → services → middleware → router → workers → start.

**Auth:** JWT (15m) + refresh tokens (168h). API keys with scope-based permissions (`resource:action:target`, e.g. `trigger:read:*`). OSP (one-shot password) auth also supported.

**Events:** Ingested via buffer worker → persisted in TimescaleDB hypertables. Real-time via SSE with Redis pub/sub for multi-instance fan-out.

**Rate limiting:** Redis-backed with in-memory fallback. Separate limits for general, ingestion, stats, and public (IP-based) endpoints.

## Web — Clean Architecture

```
web/src/
  domain/           → Entities + repository interfaces
  infrastructure/
    api/            → HTTP clients (Axios) per resource
    repositories/   → Repository implementations
    storage/        → LocalStorage adapters
  presentation/
    pages/          → Route-level components
    components/     → UI components
    hooks/          → Custom hooks (useAuth, useTriggers, useSSE…)
    stores/         → Zustand stores (theme, language, commandPalette…)
    providers/      → React Query provider
  shared/
    i18n/           → i18next (en/fr)
    useCases/       → Use case functions per domain
    themes/         → Theme definitions (catppuccin, dracula, nord…)
```

Router uses `HashRouter`. Protected routes check auth via `useAuth`. SSE connection managed in `useSSE` hook.

## Data Flow

```
External App ──POST /events──→ API (Fiber) ──buffer worker──→ TimescaleDB
                                    │
                                    └──Redis pub/sub──→ SSE hub ──stream──→ Web UI
```

## Infrastructure

- **Go 1.25** (`api/go.mod`: `go 1.25.3`)
- **PostgreSQL 16 + TimescaleDB** (`timescale/timescaledb:2.24.0-pg16`, pinned in `docker/docker-compose.yml`) — time-series event storage
- **Redis 7** — rate limiting, SSE pub/sub, session cache
- **Caddy** — production entry point: serves the web bundle and proxies the API (TLS + CloudFlare). Runs in the web image with `docker/Caddyfile`
- **Docker registry**: a private container registry (GitHub CI pushes, Komodo deploys)
