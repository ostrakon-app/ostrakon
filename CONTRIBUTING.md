# Contributing to Ostrakon

Issues and PRs welcome. If it is more than a small fix, open an issue first: I would rather agree on
the direction before you spend time on it.

## Setup

Needs Docker with Compose. Go and Node are only needed to run tools outside the containers.

```bash
make dev        # full stack with hot reload: web on :5173, API on :3001
                # first run generates a random dev JWT secret in docker/.env (git-ignored)
make dev-logs   # follow the logs
make dev-down   # stop
make dev-clean  # stop and remove the volumes (dev database included)
make help       # all targets
```

The API and the web app also have their own Makefiles: `make -C api help`, `make -C web help`.

The dev JWT secret is not in the repo: `make dev` writes `OSTRAKON_DEV_JWT_SECRET` (random, `openssl rand -hex 32`)
to `docker/.env` the first time, Compose reads that file and passes it to the API as `OSTRAKON_AUTH_JWT_SECRET`. The
file is git-ignored and kept between runs. Running `docker compose` by hand without it fails with a message pointing
at `make dev`; `make dev-env` creates it on its own.

The dev containers, network, volumes, database, user and password are all named `ostrakon`. A dev stack created
before that rename keeps its old volumes and database: run `make dev-clean` once, then `make dev`.

Migrations run inside the dev API container (the dev database has no host port):

```bash
make -C api migrate-up-dev
make -C api migrate-status-dev
```

Configuration: [docs/configuration.md](./docs/configuration.md).

## Layout

| Path | Notes |
|------|-------|
| `api/` | Go, hexagonal: `internal/core` (domain, ports, services), `internal/adapter` (HTTP, storage, workers) |
| `web/` | React and TypeScript, clean architecture: `domain`, `infrastructure`, `presentation`, `shared` |
| `docs/` | Guides and reference, English first, French for the user guides |

`api/` and `web/` share no code. The HTTP contract under `/api/v1/` is the only link between them.
The `ostra` CLI is not in this repo.

## The gate

Run this before opening a pull request:

```bash
make test && make build && make -C web lint
```

Other checks that CI runs and you may want locally:

```bash
make -C api test-integration   # needs a running Docker daemon
cd api && go test -race ./...  # when you touch concurrent code
make openapi                   # after changing handlers or routes, then commit the result
```

## Conventions

- **Tests.** A new test should fail on the code before your change. Revert the fix, run it, restore.
- **API.** Every endpoint carries its Swagger annotations. Migrations are never edited: add
  `NNN_description.up.sql` and a working `.down.sql`.
- **Web.** Every user-visible string goes through `t()` with the key in both `en` and `fr`. Use the
  `bc-*` design tokens, no hardcoded colours, and check dark and light.
- **Docs.** Update the guide that describes what you changed.

## Commits

[Conventional Commits](https://www.conventionalcommits.org/).

```
<type>[(scope)][!]: <subject>

[body]
```

- Types: `feat` `fix` `perf` `refactor` `doc` `test` `ci` `build` `chore`
- Scopes: `api` `web` `docs` `docker` `root`
- Subject: 72 characters at most, English, imperative mood ("add", not "added")
- Body wrapped at 100 characters, saying why more than what
- Breaking change: `!` before the colon

No AI attribution trailer in commits: no `Co-Authored-By` line for a tool, no "generated with"
footer. You can use whatever tools you like, you are responsible for what you submit.

## Pull requests

- One logical change per pull request.
- Fill the template, link the issue.
- The gate passes, and new behaviour has a test.

## Licence

Contributions are accepted under the project licence, AGPL-3.0. Conduct:
[Code of Conduct](https://github.com/ostrakon-app/.github/blob/main/CODE_OF_CONDUCT.md). Security issues go through [SECURITY.md](./SECURITY.md),
not public issues.
