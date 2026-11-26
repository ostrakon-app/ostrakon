# CI

Every workflow job runs on GitHub-hosted runners (`runs-on: ubuntu-latest`). No workflow of this repository targets a
self-hosted runner: it is public, and a pull request must never execute on a machine of the maintainers.

## Workflows

| Workflow | Runs on | What |
|----------|---------|------|
| `ci.yml` | push to `main`, dispatch | API unit tests (`go test -race`), API integration tests (testcontainers, needs Docker, available on the hosted image), web lint, typecheck and tests, then the `api` and `web` images pushed to `ghcr.io/ostrakon-app/{api,web}:<sha>` |
| `release.yml` | dispatch (patch, minor, major) | gate on a green `ci.yml` run, build, changelog, tag, push `:vX.Y.Z` then `:latest`, GitHub release. See `features/release-image-gating.md` |
| `openapi-check.yml` | push, pull request | fails when `api/docs` or `docs/openapi.json` differs from a fresh `make openapi` |
| `release-script-check.yml` | push, pull request | shellcheck and tests of `scripts/release-push.sh` and `scripts/ci-green-gate.sh`, plus `scripts/check-caddy-redaction.sh` (same `redact_log` snippet in both Caddyfiles) |

Registry login uses `GITHUB_TOKEN` (`packages: write` in `ci.yml` and `release.yml`), no other secret.

## Docker build

- `docker/setup-buildx-action` (docker-container driver) and the `type=gha` layer cache, scopes `api` and `web`.
- `release.yml` phase 1 (`push: false`) builds and caches the layers; phase 2 (`push: true`) hits the cache, same build
  args and same `APP_BUILD_DATE`. If the cache was evicted in between, phase 2 rebuilds the same layers: slower,
  never different.
- `actions/setup-go` caches the Go modules, `pnpm/action-setup` installs pnpm into `${{ runner.temp }}/setup-pnpm`.

## Tests that need Docker

- Integration tests use testcontainers: random container names and ports, one Ryuk reaper per test session, no fixed
  network.
- They are never served from the Go test cache (`-count=1` in `make -C api test-integration`): Go does not track
  Docker or the testcontainers image, so a cached pass would hide an infrastructure change.
- `scripts/check-web-caddy.sh` (Caddy configuration of the web image, run by hand) expects the client IP seen by Caddy
  to be the `bridge` gateway for a loopback request: it depends on the daemon's networking.

## Only a real run shows

- Cold-cache durations and the memory of the integration job.
- Docker Hub pull limits for the TimescaleDB and Ryuk images.
- The release workflow itself: validated on the next release.
