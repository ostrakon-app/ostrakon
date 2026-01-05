# Becounted Codebase Structure

## Directory Layout

```
becounted/
├── cmd/
│   └── api/              # Application entrypoints
│       ├── main.go       # CLI commands setup (Cobra)
│       ├── serve.go      # Server startup command
│       └── migrate.go    # Database migration command
├── internal/
│   ├── adapter/          # External adapters (Hexagonal Architecture)
│   │   ├── api/          # HTTP API layer
│   │   │   ├── router.go # Route definitions
│   │   │   ├── handler/  # Request handlers
│   │   │   ├── middleware/# Auth, rate limiting
│   │   │   └── dto/      # Data Transfer Objects
│   │   ├── sse/          # Server-Sent Events
│   │   │   ├── client.go
│   │   │   ├── manager.go
│   │   │   ├── publisher.go
│   │   │   └── subscriber.go
│   │   ├── storage/      # Database adapters
│   │   │   ├── postgres/ # PostgreSQL repositories
│   │   │   └── redis/    # Redis cache
│   │   └── worker/       # Background workers
│   │       ├── ingest.go # Event ingestion worker
│   │       └── retention.go # Data retention worker
│   ├── config/           # Configuration handling
│   │   └── config.go     # koanf config loader
│   ├── core/             # Business logic (Hexagonal Architecture)
│   │   ├── domain/       # Domain entities
│   │   ├── port/         # Interface definitions (repositories)
│   │   └── service/      # Business logic services
│   └── telemetry/        # Prometheus metrics
├── migrations/           # SQL migration files
├── docs/                 # Swagger generated documentation
├── data/                 # Runtime data (e.g., GeoIP database)
└── db/                   # Database initialization scripts
```

## Architecture Pattern
The project follows **Hexagonal Architecture** (Ports and Adapters):
- **Domain**: Core business entities in `internal/core/domain/`
- **Ports**: Interface definitions in `internal/core/port/`
- **Services**: Business logic in `internal/core/service/`
- **Adapters**: External integrations in `internal/adapter/`

## Key Files
- `cmd/api/main.go` - Application entry point
- `internal/adapter/api/router.go` - All HTTP routes
- `internal/core/port/repository.go` - Repository interfaces
- `internal/config/config.go` - Configuration structure
- `config.yaml.example` - Configuration template
