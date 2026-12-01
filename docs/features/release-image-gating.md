# Release gating

## CI gating

`ci.yml` runs on every push to `main`. The `api` image job (`needs: [api-unit, api-integration]`) only runs once the unit (`go test -race`) and integration tests pass. The `web` job lints, typechecks, tests, then builds. Both push `:<sha>`.

A `ci.yml` run with conclusion `success` on a SHA therefore means api-unit, api-integration and web all passed on it.

## After the release

The release deploys nothing. It pushes the `ostrakon-api` and `ostrakon-web` images with tag and digest. Infra pins `tag@digest` in its compose and runs the redeploy with `--no-deps api`, then `--no-deps web`, never the whole stack and never the database.

## Release

`release.yml` does not promote the `:<sha>` images. It:

Order of a run (two phases, nothing is published before the tag exists):

1. `scripts/ci-green-gate.sh` checks that CI is green on the commit it runs on: lists the `ci.yml` runs of the exact SHA (`gh run list --commit <sha> --json headSha,status,conclusion`) and keeps a run with `status == completed` and `conclusion == success` (jq, no `--status success` filter: the runs API query missed a green run, BEC-289), then checks the three job conclusions. Polls up to 10 times, 30 s apart (`CI_GATE_ATTEMPTS`, `CI_GATE_SLEEP`) for indexing lag or a run still in progress, then fails before building and lists the runs found with their conclusions. Tested by `scripts/test-ci-green-gate.sh` (stubbed `gh`, run by `release-script-check.yml`).
2. Phase 1, build only: builds the api and web images from that commit with `APP_VERSION=vX.Y.Z`, `APP_COMMIT`, `APP_BUILD_DATE`, `push: false`. A broken build stops the run with nothing published. Layers land in the build cache (`gha`, see `../ci.md`).
3. Generates `CHANGELOG.md`, then `scripts/release-push.sh vX.Y.Z`: pins `OSTRAKON_VERSION=vX.Y.Z` in `deploy/selfhost/.env.example`, commits it with the changelog, tags, one `git push --atomic` of branch and tag (details below).
5. Phase 2, publish: pushes `:vX.Y.Z` for api and web (cache hit on the phase 1 layers), then promotes `:prod` with `docker buildx imagetools create` from `:vX.Y.Z`. `:prod` moves last, only once both `:vX.Y.Z` are in the registry.
6. GitHub release (with the bctl archives). Nothing is deployed (see "After the release").

The binary and the bundle carry the tag, see `build-info.md`. The `:<sha>` images from CI are only a CI artifact now. The Docker layer cache (`gha` with the same scopes as `ci.yml`) keeps the build and the push fast.

## What `vX.Y.Z` points at

The `chore(release): vX.Y.Z` commit R = released commit (the dispatched SHA, `APP_COMMIT` of both images) + `CHANGELOG.md` + the `OSTRAKON_VERSION=` line of `deploy/selfhost/.env.example` (set to `vX.Y.Z`, so a clone of the tag pulls the images of that tag). Whether or not `main` moved, the tag never includes a commit the images were not built from. `release-push.sh` refuses a version that is not `vMAJOR.MINOR.PATCH` and a `.env.example` without exactly one active `OSTRAKON_VERSION=` line, before any commit, tag or push.

- `main` did not move: R is pushed as a fast-forward, `main` = R = tag.
- `main` moved during the run: R is merged (no-ff, `chore(release): merge vX.Y.Z into main`) into the new tip and the merge is pushed. The tag stays on R, which is an ancestor of `main`, so tag history and git-cliff (`tag_pattern`) keep working. `main` carries the extra commits, the tag does not; they ship in the next release. The merge runs on a detached checkout of the new tip, so `release-push.sh` puts the working tree back on R on every exit (success, conflict, rejected push). Phase 2 therefore builds from exactly the released commit's tree: the images contain the same code as the tag and `APP_COMMIT`. Neither `CHANGELOG.md` nor `deploy/selfhost/.env.example` is in an image context (api context is `./api`; web context is the repo root but `web/Dockerfile` copies only `web/`, `docs/api.md`, `docs/openapi.json` and `docker/Caddyfile`), so the release commit does not change what the images contain and does not invalidate the phase 1 cache.
- `ostra version` and `/api/v1/version` report `APP_COMMIT` = R's parent, not R and not `main`.

`CHANGELOG.md` is generated from the released commit, so commits that landed during the run appear in the next release's section. If `CHANGELOG.md` was edited on `main` meanwhile, the merge conflicts (see below).

## Failure modes

| Case | Result |
|------|--------|
| CI gate red or missing | Fails before building. Nothing built or pushed. |
| Image build fails (phase 1) | Run stops. No tag, no changelog commit, nothing in the registry. |
| `main` moved during the build | `release-push.sh` merges R into the new tip, pushes, tag on R. Run continues. |
| Push rejected (race with another push) | Re-fetch, re-merge, retry (3 attempts, `RELEASE_MAX_RETRIES`). After that: fails, nothing pushed, no image pushed. |
| Merge conflict (`CHANGELOG.md` edited on `main`) | Fails, nothing pushed, no image pushed. Re-run the release. |
| Tag already exists (local or remote) | Fails before committing. No image pushed. |
| Image push fails (phase 2) | Tag and changelog are already on the remote, `:latest` unchanged. The run is red. Recovery: delete the tag (`git push origin :refs/tags/vX.Y.Z`; the changelog commit stays, a rerun regenerates the file) and re-run the release. Otherwise the next run computes the following version and skips this one. |
| `:latest` promotion fails | `:vX.Y.Z` is in the registry, `:latest` is not moved. Re-run `docker buildx imagetools create -t <image>:latest <image>:vX.Y.Z` by hand. |
| Two releases dispatched together | The `ostrakon-release` concurrency group (`cancel-in-progress: false`) queues the second run behind the first. It then recomputes the version from the tags, so it releases the next one. GitHub keeps only one pending run per group: a third dispatch replaces the queued second. |

The only state left behind by a failure is a tag and a changelog commit with no matching images (phase 2 failure), never images or `:latest` without a tag. `:latest` is only ever pushed after the tag.

## Tests

`scripts/test-release-push.sh` runs `release-push.sh` against local bare repos (CI: `release-script-check.yml`, with shellcheck): main unmoved, main moved, merge conflict, tag exists, push rejected once, push always rejected, `.env.example` without a version line, malformed version. It also checks that `git diff --name-only <released> <tag>` lists exactly `CHANGELOG.md` and `deploy/selfhost/.env.example`, and that the latter differs by its `OSTRAKON_VERSION=` line only. The image push is modelled by a marker file written only after the script succeeds. The YAML wiring, `build-push-action` and the registry are only exercised by a real release.

## Timing

A release needs a finished green CI run: the API image job ends about 15 min after the push. Start the release once the run is green; it fails before building if not.

## Known limit: second release right after a release

`release.yml` releases the HEAD of the dispatched ref, then pushes a `chore(release)` changelog commit to `main`. That commit has no `ci.yml` run, so the gate (`gh run list --workflow ci.yml --commit <sha>`) finds nothing on the new HEAD and a second release dispatched right after the first fails before building.

Workaround: land a real commit and wait for its green CI run, or trigger a `ci.yml` run on the new HEAD (workflow dispatch on `main`) and wait for it to go green, then start the release.

## Flaky test

A failed `api-unit` or `api-integration` means no green run for that SHA. Re-run the failed jobs from the Actions run (same SHA, no new commit), then start the release.

Rollback to a released version does not go through CI: pin the older `tag@digest` in infra, or re-point `:prod` with `deploy.yml`.

## Known gap: `v0.0.2` has no changelog section

`CHANGELOG.md` is regenerated from the whole history at every release (`git-cliff --tag vX.Y.Z --output CHANGELOG.md`), so a hand-written entry would be overwritten. `v0.0.2` and `v0.1.0` were both created on the same commit (`040acbc`). git-cliff groups commits by the last tag that contains them, so the single fix of that range (`b80b44a`, migration 022 `CONCURRENTLY`) is listed under `0.1.0`. The fix did ship in `v0.0.2`. `cliff.toml` cannot express this, and the tags are not rewritten, so the gap stays.
