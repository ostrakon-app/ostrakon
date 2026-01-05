# Becounted Project Overview

## Purpose
Becounted is an **event tracking service** with OSP (One Single Password) authentication. It provides a REST API for:
- User authentication with JWT tokens
- Event triggers management
- Event ingestion and statistics (time-series)
- API key management
- Real-time event streaming via SSE (Server-Sent Events)
- Multi-tenant support with trigger sharing

## Tech Stack

### Backend
- **Language**: Go 1.25.3 (note: README says 1.21+, go.mod says 1.25.3)
- **Web Framework**: Fiber v2 (high-performance HTTP framework)
- **Database**: PostgreSQL 15+ with **TimescaleDB extension** (time-series storage)
- **Cache**: Redis (caching, pub/sub, rate limiting)
- **API Documentation**: Swagger/OpenAPI (swaggo/swag)
- **CLI**: Cobra (command-line interface)
- **Authentication**: JWT (golang-jwt/jwt/v5)
- **Password Hashing**: Argon2 (via golang.org/x/crypto)
- **Migrations**: golang-migrate/migrate/v4
- **Configuration**: koanf (YAML + environment variables with `BECOUNTED_` prefix)
- **Metrics**: Prometheus (prometheus/client_golang)

### Infrastructure
- Docker & Docker Compose for containerization
- PostgreSQL with TimescaleDB and Redis as Docker services

## Main Features
1. **Authentication**: Register, login, JWT tokens, refresh tokens, OSP, rotate
2. **Triggers**: Create and manage event triggers with tags
3. **Events**: Track events, batch ingestion, statistics with time buckets
4. **API Keys**: Generate API keys with scopes for programmatic access
5. **SSE**: Real-time event streaming (configurable max clients, heartbeat, batching)
6. **Tenants**: Multi-tenant support with member management and roles
7. **Sharing**: Share triggers with other users via invitations
8. **Public Triggers**: Public triggers with IP-based rate limiting
9. **GeoIP**: Optional location detection from IP addresses

## Configuration
- Config loaded from: `config.yaml` or `config.yml`
- Environment variables override with prefix: `BECOUNTED_`
  - Example: `BECOUNTED_SERVER_PORT=3000`
- Key config sections: server, database, redis, auth, buffer, geoip, sse

## SSE Configuration Options
```yaml
sse:
  enabled: true
  max_clients: 50000
  max_clients_per_user: 10
  heartbeat_interval: 30s
  client_buffer_size: 1000
  batch_size: 100
  batch_delay: 10ms
```

## API Endpoints Base
- Base URL: `/api/v1`
- Health check: `/health`
- Metrics: `/metrics`
- Swagger docs: `/swagger/*`

## Known Project Issues
- README.md has outdated API endpoint documentation (routes don't match actual code)
- config.yaml.example is missing SSE configuration section
