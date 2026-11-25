# CI runners (BEC-282)

Every workflow job runs on the self-hosted runners by default. Hosted `ubuntu-latest` stays one command away.

## Labels and the `CI_RUNS_ON` switch

Every job has:

```yaml
runs-on: ${{ fromJSON(vars.CI_RUNS_ON || '["self-hosted","linux","x64","home"]') }}
```

- `CI_RUNS_ON` is a repository variable holding a JSON value (a string or an array of labels).
- Unset (default) → `["self-hosted","linux","x64","home"]`: the self-hosted runners. Two jobs run in parallel, one per instance.
- The labels belong to infra (INFRA-36). Do not change them here.

Fallback to hosted, and back:

```bash
gh variable set CI_RUNS_ON -b '"ubuntu-latest"'   # hosted (note the inner double quotes)
gh variable delete CI_RUNS_ON                      # back to the self-hosted default
```

The value takes effect on the next run, nothing to commit. A run already queued for the home runners keeps waiting: cancel and re-run it.

## What depends on the runner type

Switch: `runner.environment == 'github-hosted'`.

| What | Hosted | Self-hosted |
|------|--------|-------------|
| `actions/setup-go` cache | on | off, `GOMODCACHE` / `GOCACHE` stay on the VM's disk |
| Docker layer cache | `type=gha` (scopes `api`, `web`) | none declared, the daemon's build cache persists |
| Buildx | `docker/setup-buildx-action` (docker-container driver) | not set up, the VM's default builder (docker driver) |
| Docker client config | the runner's | per job (`scripts/ci-docker-config.sh`), see below |
| pnpm | store is empty each run | store persists in the user's home |

The docker driver cannot export or import `type=gha`, hence no cache options there. It supports what the workflows use: `load: true`, `push`, and the `bctl` named build context (`build-contexts: bctl=./dist-site`). `docker buildx imagetools` talks to the registry only, no builder needed.

`release.yml` phase 1 (`push: false`) builds and keeps the layers in the daemon's build cache; phase 2 (`push: true`) hits it, same build args and same `APP_BUILD_DATE`. If the cache was pruned in between, phase 2 rebuilds the same layers: slower, never different.

## Sharing one machine: concurrency rules

Both instances run as the same OS user against one Docker daemon. So:

- Names, tags and ports a job creates carry the run id (`${{ github.run_id }}-${{ github.run_attempt }}`) or are random: container and image of `bctl-site-check.yml`, loopback port picked by Docker (`-p 127.0.0.1::80`), `scripts/check-web-caddy.sh` (`$$` names, random ports), `scripts/test-install.sh` (python `http.server` on port 0).
- Integration tests use testcontainers: random container names and ports, one Ryuk reaper per test session, no fixed network. Do not add a global cleanup (`docker rm $(docker ps -aq)`, `docker system prune`): it would kill the other job's containers.
- Integration tests are never served from the Go test cache (`-count=1` in `make -C api test-integration`): the self-hosted runner keeps the cache, and Go does not track Docker, the testcontainers image or the daemon, so a cached pass would hide an infrastructure change without starting a container. Unit tests (`make test`, `-race`, pure Go) stay cacheable.
- A job removes only what it created, in an `if: always()` step.
- Registry credentials: both instances share `~/.docker/config.json`, and `docker/login-action` logs out at the end of the job. Self-hosted jobs point `DOCKER_CONFIG` at `${{ runner.temp }}/docker-config` first, so one job's logout cannot break the other's push.
- CI image tags are `:<sha>`. Two jobs of the same commit build the same bits (api and web are different repositories); two commits differ by tag.
- No step assumes a clean machine. `actions/checkout` runs `git clean -ffdx` and `git reset --hard` by default: `node_modules/`, `dist/`, `dist-site/` from a previous job are gone before the job starts. `pnpm install --frozen-lockfile` then fills `node_modules` from the persistent store.
- `pnpm/action-setup` installs into `${{ runner.temp }}/setup-pnpm`, not the shared `~/setup-pnpm`.

## Runner requirements

Not installed by an action, so the runner must provide them. `scripts/ci-require-tools.sh` runs at the start of each job and lists every missing tool at once.

| Tool | Used by |
|------|---------|
| `git`, `gh` | checkout, release (`gh run list`), `release-push.sh` |
| `docker` with buildx plugin | image builds, bctl site check, `imagetools` |
| `shellcheck` | `bctl-release-check`, `release-script-check` |
| `make`, C compiler (`build-essential`) | `make openapi`, `go test -race` (cgo) |
| `curl`, `jq`, `python3`, `openssl`, `awk`, `sed` | install.sh tests, site and caddy checks, Komodo webhook |
| `tar`, `gzip`, `sha256sum`, `cmp` (coreutils, diffutils) | bctl archives and checks |
| Docker Hub and the private container registry reachable | testcontainers (TimescaleDB image, Ryuk), builds, push |

Provided by setup actions (shared tool cache): Go, Node.js, pnpm. `git-cliff` runs as a container action (docker).

## Only a real run shows

- The runner user can use the Docker socket, and Ryuk can start (privileged container) for the integration tests.
- `check-web-caddy.sh` expects the client IP seen by Caddy to be the `bridge` gateway for a loopback request: depends on the daemon's networking.
- Buildx plugin location: `ci-docker-config.sh` links `~/.docker/cli-plugins`; plugins installed system-wide are unaffected.
- That `docker/build-push-action` accepts the default builder (docker driver) for `push: false`, `load: true` and the named context, and the attestation default with that driver.
- Cold-cache durations, memory with two integration jobs at once, Docker Hub pull limits, disk growth of the build cache.
- The release workflow itself: validated on the next release.
