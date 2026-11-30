<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./.github/assets/ostrakon-symbol-dark.svg">
  <img src="./.github/assets/ostrakon-symbol-light.svg" alt="Ostrakon" width="96">
</picture>

# Ostrakon

Event and counter tracking. Create triggers, send events to them over HTTP, read counts and
breakdowns, follow them live.

[![CI](https://img.shields.io/github/actions/workflow/status/ostrakon-app/ostrakon/ci.yml?branch=main&style=flat&label=CI)](https://github.com/ostrakon-app/ostrakon/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/ostrakon-app/ostrakon?style=flat)](https://github.com/ostrakon-app/ostrakon/releases)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue?style=flat)](./LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/ostrakon-app/ostrakon?filename=api/go.mod&style=flat)](./api/go.mod)
[![Docs](https://img.shields.io/badge/docs-docs.ostrakon.dev-blue?style=flat)](https://docs.ostrakon.dev)

[Docs](https://docs.ostrakon.dev) · [Install](#install) · [Releases](https://github.com/ostrakon-app/ostrakon/releases) · [Version française](./README.fr.md)

</div>

> [!NOTE]
> Status: early. The API and the web app work and are in daily use by the author. Self-hosting
> runs from the published images on ghcr.io, or from a clone of the repo (see [Install](#install)).

## What is in this repo

| Path | Content |
|------|---------|
| `api/` | Go backend: Fiber, PostgreSQL with TimescaleDB, Redis, Server-Sent Events for live updates |
| `web/` | React and TypeScript frontend, built with Vite |
| `docker/` | Compose files and container configs |
| `docs/` | User guides, API reference, architecture, configuration |

Authentication uses a one-shot password (OSP) instead of an email and password pair. The server
generates it at registration, so there is no weak password to pick and no email to give.

> [!IMPORTANT]
> The OSP is shown once. If you lose it while you are logged in, rotate it. If you are logged out,
> there is no recovery route. Details: [docs.ostrakon.dev/guides/authentication](https://docs.ostrakon.dev/guides/authentication/).

Scripts and agents use API keys with scoped permissions (`resource:action:target`, for example
`trigger:read:*`).

## Install

There is no hosted offer: you run your own instance.

### Self-host

The community edition runs on Docker with Compose. The stack lives in
[`deploy/selfhost`](./deploy/selfhost/README.md): API, web app behind Caddy, PostgreSQL with
TimescaleDB and Redis, configured by a single `.env` file.

```bash
git clone https://github.com/ostrakon-app/ostrakon.git
cd ostrakon/deploy/selfhost
cp .env.example .env     # fill the three secrets
docker compose up -d     # pulls ghcr.io/ostrakon-app/{api,web}
```

The stack pulls the published images (`OSTRAKON_VERSION` in `.env` picks the tag, for example
`v0.9.0`). To build them from the clone instead, see the
[self-host README](./deploy/selfhost/README.md#install).

> [!WARNING]
> Whoever registers first on an empty instance becomes admin, so register before you expose it.

Details in the [self-host README](./deploy/selfhost/README.md).

Every setting is an `OSTRAKON_*` environment variable, see
[docs/configuration.md](./docs/configuration.md). For development, `make dev` starts a stack with
hot reload (web on :5173, API on :3001).

### Community edition

The community edition is the default: the API with plan limits and quotas
switched off. Details: [docs/features/editions.md](./docs/features/editions.md).

## CLI

`ostra` is the terminal client for the same API, in its own repo:
[ostrakon-app/ostra](https://github.com/ostrakon-app/ostra). Released from its own repo: install
it with the install script or a release binary, see the [CLI guide](https://docs.ostrakon.dev/guides/cli/).

## Documentation

Entry point: [docs/index.md](./docs/index.md).

- [Getting started](https://docs.ostrakon.dev/guides/getting-started/)
- [Authentication](https://docs.ostrakon.dev/guides/authentication/)
- [API keys](https://docs.ostrakon.dev/guides/api-keys/)
- [Configuration](./docs/configuration.md)
- [Architecture](./docs/architecture.md)
- [Troubleshooting](https://docs.ostrakon.dev/guides/troubleshooting/)

The API reference is served at `/swagger/` on a running server, and generated into
[docs/openapi.json](./docs/openapi.json).

## Related repos

- [ostrakon-app/ostra](https://github.com/ostrakon-app/ostra): the CLI
- [ostrakon-app/claude-code-plugin](https://github.com/ostrakon-app/claude-code-plugin): Claude Code plugin

## Contributing

[CONTRIBUTING.md](./CONTRIBUTING.md). Security reports: [SECURITY.md](./SECURITY.md).

## Licence

AGPL-3.0, see [LICENSE](./LICENSE). The `ostra` CLI is MIT and lives in its own repo.
