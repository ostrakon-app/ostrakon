# BeCounted API

Go backend — Fiber, PostgreSQL/TimescaleDB, Redis.

## Documentation

All project docs live in the [docs/](../docs/) directory at the repo root.

- [Architecture](../docs/architecture.md)
- [API overview](../docs/api.md)
- [Auth reference](../docs/auth.md)
- [Configuration](../docs/configuration.md)

Swagger/OpenAPI served at `/swagger/` when running.

## Quick start

```bash
cp config.yaml.example config.yaml
make docker-up     # Start PostgreSQL + Redis
make migrate-up    # Apply migrations
make run           # Start server
```

## Commands

```bash
make help          # All targets
make build         # Build binary
make test          # Run tests
make lint          # golangci-lint
make swagger       # Regenerate Swagger docs
```
