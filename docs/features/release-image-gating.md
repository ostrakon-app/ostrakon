# Release gating

## CI gating

`ci.yml` runs on every push to `main`. The `api` image job (`needs: [api-unit, api-integration]`) only runs once the unit (`go test -race`) and integration tests pass. The `web` job lints, typechecks, tests, then builds. Both push `:<sha>`.

A `ci.yml` run with conclusion `success` on a SHA therefore means api-unit, api-integration and web all passed on it.

## Release

`release.yml` does not promote the `:<sha>` images. It:

1. Checks (`gh run list --workflow ci.yml --commit <sha> --status success`, then the three job conclusions) that CI is green on the commit it runs on. Fails before building otherwise.
2. Rebuilds the api and web images from that commit with `APP_VERSION=vX.Y.Z`, `APP_COMMIT`, `APP_BUILD_DATE`, and pushes `:vX.Y.Z` and `:prod`.
3. Changelog, tag, GitHub release, Komodo redeploy (unchanged).

The binary and the bundle carry the tag, see `build-info.md`. The `:<sha>` images from CI are only a CI artifact now. The Docker layer cache (`gha`, same scopes as `ci.yml`) keeps the rebuild fast.

## Timing

A release needs a finished green CI run: the API image job ends about 15 min after the push. Start the release once the run is green; it fails before building if not.

## Flaky test

A failed `api-unit` or `api-integration` means no green run for that SHA. Re-run the failed jobs from the Actions run (same SHA, no new commit), then start the release.

Rollback to a released version does not go through CI: use `deploy.yml`.
