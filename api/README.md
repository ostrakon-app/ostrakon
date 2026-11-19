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

The simplest way is the dev stack from the repo root (`make dev`), which starts PostgreSQL, Redis, the API and the web app. Then:

```bash
make -C api migrate-up-dev   # apply pending migrations on the dev DB
```

To run the API on the host instead, point `config.yaml` at a reachable PostgreSQL and Redis (the dev compose files do not publish their ports):

```bash
cp config.yaml.example config.yaml
make migrate-up    # Apply migrations
make run           # Start server
```

## Commands

```bash
make help                # All targets
make build               # Build the API binary (regenerates Swagger first)
make build-cli           # Build the bctl CLI
make run                 # Run the server locally
make test                # Run tests
make test-integration    # Integration tests (requires Docker)
make test-coverage       # Tests + coverage HTML
make swagger             # Regenerate Swagger docs
make openapi             # Swagger docs + sync docs/openapi.json
make migrate-up          # Apply pending migrations (also migrate-down, migrate-status, migrate-force, migrate-create)
make migrate-up-dev      # Same on the dev DB, inside the dev container (also migrate-down-dev, migrate-status-dev)
make seed-geo            # Seed geolocated dev events (requires make dev)
make clean               # Remove build artifacts
```
