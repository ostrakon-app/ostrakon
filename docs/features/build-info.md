# Build info

Every image carries its build identity: version, commit, build date. The web app shows it in Settings > About, the API logs it at startup and exposes it on an authenticated endpoint.

## Where it is injected

| Image | Build args | Mechanism |
|-------|------------|-----------|
| `ostrakon-api` | `APP_VERSION`, `APP_COMMIT`, `APP_BUILD_DATE` | `go build -ldflags "-X .../internal/buildinfo.Version=..."` (`api/Dockerfile`) |
| `ostrakon-web` | same three | exported as `VITE_APP_VERSION`, `VITE_APP_COMMIT`, `VITE_APP_BUILD_DATE`, read by Vite `define` as `__APP_VERSION__`, `__APP_COMMIT__`, `__APP_BUILD_DATE__` (`web/Dockerfile`) |

Defaults (no build arg, plain `go build`, `make dev`): `dev` / `unknown` / `unknown`. The dev stack builds with `Dockerfile.dev` and never receives the args, so it shows `dev`.

`ci.yml` passes the args to both images on every push to `main`:

- `APP_VERSION` = `main-<7-char sha>` (the tag name on a tag build)
- `APP_COMMIT` = full `${{ github.sha }}`
- `APP_BUILD_DATE` = UTC RFC3339 (`date -u +%Y-%m-%dT%H:%M:%SZ`)

`release.yml` rebuilds both images from the released commit (same Dockerfiles, same build-args shape, same `scope` build cache as `ci.yml`) with `APP_VERSION=vX.Y.Z`, then pushes `:vX.Y.Z` and `:latest`. It does not retag the `main-<short sha>` image, so after a release `GET /api/v1/system/info` returns `version: "vX.Y.Z"` and Settings > About shows the changelog link. `APP_COMMIT` is the commit that was built; the release tag points at the following `chore(release)` changelog commit.

The web client refetches the system info when the tab regains focus and when Settings > About opens (stale after 60 s), so the badge and the "different build" banner notice a deploy without a reload. The stale-bundle check compares the web commit with the API `commit` when the API sends it (instance admin). Other accounts get no commit, so the check compares the web version with the API `version`; an unidentified build (`dev`, `unknown`) on either side never counts as a mismatch.

## Endpoint

`GET /api/v1/system/info`, any authenticated account (JWT or API key), rate limited like the other authenticated GETs. Not part of `/health` nor of any unauthenticated route.

The payload depends on the caller. Instance admins (plan `admin`) get the full body below. Any other account gets only `version`, `edition` and `plans_enabled`: `commit`, `build_date`, `environment`, `migration` and `timescaledb_version` are omitted.

```json
{
  "version": "main-bcd0d51",
  "commit": "bcd0d51a3f9e2c7b8d4e5f6a7b8c9d0e1f2a3b4c",
  "build_date": "2026-11-18T10:30:00Z",
  "environment": "prod",
  "edition": "saas",
  "plans_enabled": true,
  "migration": { "applied": 42, "expected": 42, "dirty": false },
  "timescaledb_version": "2.24.0"
}
```

- `commit`, `build_date`, `environment`, `migration` and `timescaledb_version` are admin only, absent for any other account.
- `environment`: value of `OSTRAKON_ENV` (the dev compose stack sets `dev`), `prod` when unset.
- `edition` (`community` or `saas`) and `plans_enabled`: the effective configuration, see [Editions](./editions.md).
- `migration.applied` / `dirty`: row of `schema_migrations`. `expected`: highest migration embedded in the binary. `applied < expected` means a pending migration.
- `timescaledb_version`: `pg_extension`, cached 5 minutes, omitted when the extension is absent or the lookup fails (the endpoint never fails on it).
- A failing `schema_migrations` read returns `500`.

## Build locally with args

```bash
docker build -f api/Dockerfile \
  --build-arg APP_VERSION=v9.9.9 \
  --build-arg APP_COMMIT=$(git rev-parse HEAD) \
  --build-arg APP_BUILD_DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
  -t ostrakon-api:local api

docker build -f web/Dockerfile \
  --build-arg APP_VERSION=v9.9.9 \
  --build-arg APP_COMMIT=$(git rev-parse HEAD) \
  --build-arg APP_BUILD_DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
  -t ostrakon-web:local .
```

Without Docker: `cd api && go build -ldflags "-X github.com/ostrakon-app/ostrakon/api/internal/buildinfo.Version=v9.9.9" ./cmd/api`.
