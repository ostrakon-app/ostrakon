# Release image gating

## Image gating

`ci.yml` runs on every push to `main`. Both images are tagged `:<sha>`, and only appear once their tests pass:

- `becounted-web:<sha>` — pushed after lint, typecheck and tests (same job).
- `becounted-api:<sha>` — pushed after `api-unit` (`go test -race`) and `api-integration` succeed on that SHA (`needs` on the `api` job).

So `release.yml` checking that both images exist is proof that the tests passed on that exact SHA. No manual check of the component CIs.

## Timing

The API image appears about 15 min after the push (integration tests, then build). It used to appear within a few minutes. Start the release once both images exist; `release.yml` fails before tagging if one is missing.

## Flaky test

A failed `api-unit` or `api-integration` means no API image for that SHA. Re-run the failed job (or "Re-run failed jobs") from the Actions run: the `api` job follows once both are green, and the image is pushed for the same SHA. No new commit needed.

Rollback to a released version does not go through CI: use `deploy.yml`.
