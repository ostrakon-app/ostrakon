# Ostrakon

Event and counter tracking service. Create triggers, send events to them over HTTP, read counts and breakdowns, follow them live.

- **API** (`api/`) — Go, Fiber, PostgreSQL/TimescaleDB, Redis, Server-Sent Events for real time
- **Web app** (`web/`) — React/TypeScript, Vite
- **CLI** (`ostra`) — terminal client for the same API (`api/cmd/ostra`)

## Documentation

- User guides: [docs.ostrakon.dev](https://docs.ostrakon.dev) (English and French). The API reference of the installed version is in the web app, under `#/docs`
- [docs/](./docs/) — project documentation, entry point [docs/index.md](./docs/index.md)

## Dev quick start

Needs Docker with Compose.

```bash
make dev        # full stack with hot reload: web on :5173, API on :3001
                # first run generates a random dev JWT secret in docker/.env (git-ignored)
make dev-logs   # follow the logs
make test       # API + web tests
make build      # API binary + web assets
make dev-down   # stop (make dev-clean also removes the volumes)
make help       # all targets
```

The API and the web app also have their own Makefiles: `make -C api help`, `make -C web help`.

## CLI

```bash
curl -fsSL https://ostrakon.dev/install.sh | sh
```

Installs `ostra` in `~/.local/bin`. Details: [docs/cli/ostra.md](./docs/cli/ostra.md).

## Licence

AGPL-3.0, see [LICENSE](./LICENSE). Copyright (C) 2026 Hokanosekai.
