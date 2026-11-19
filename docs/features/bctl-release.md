# bctl release and install (BEC-267)

`bctl` ships as prebuilt binaries, installable without a Go toolchain. The web image serves them at
`https://ostrakon.dev/bctl/` (the repository is private, so anonymous GitHub downloads 404, BEC-276); the
GitHub release keeps the same files for anyone with access.

## Release assets

`release.yml` runs `scripts/build-bctl.sh <version> <commit> <date> <outdir>` after the CI-green gate and
before any image is pushed. It produces, for linux and darwin on amd64 and arm64:

- `bctl_<version>_<os>_<arch>.tar.gz` containing `bctl` and `LICENSE`
- `SHA256SUMS` (`sha256sum` format, `<hash>  <file>`)

Build flags: `CGO_ENABLED=0`, `-trimpath`, `-ldflags "-s -w -X main.Version=… -X main.Commit=… -X main.BuildDate=…"`.
Same values as the image build args `APP_VERSION`, `APP_COMMIT`, `APP_BUILD_DATE`. The "Create GitHub Release"
step attaches the archives and `SHA256SUMS`.

A plain script was preferred over goreleaser: four fixed targets, no new tool or config to pin, and the same
script runs locally and in the dry run.

## Served by the site (BEC-276)

`scripts/stage-bctl-site.sh <version> dist dist-site` runs right after `build-bctl.sh` in `release.yml`. It copies
(never rebuilds) the archives and checks them against `SHA256SUMS`, so the site and the GitHub release are
byte-identical:

```
dist-site/
  vX.Y.Z/bctl_vX.Y.Z_<os>_<arch>.tar.gz   (4)
  vX.Y.Z/SHA256SUMS
  vX.Y.Z/VERSION                          "vX.Y.Z\n"
  latest -> vX.Y.Z                        symlink, no second copy
```

`web/Dockerfile` has an empty stage `FROM scratch AS bctl` and `COPY --from=bctl / /srv/bctl/`. `release.yml`
passes `build-contexts: bctl=./dist-site` to the web build, which replaces the empty stage (ci.yml, local and dev
builds pass nothing and ship no archives). The same `build-contexts` goes to the phase 1 build and the phase 2
push, so the layers are a cache hit and the pushed image is the one that was built. The archives are therefore in
the image before anything is pushed and reach users only through the usual order (tag and changelog pushed, then
`:vX.Y.Z`, then `:prod`, see `release-image-gating.md`).

Only the deployed version is served: the next release replaces the directory. Older versions: the GitHub release
(repo access) or `go install`. Size: the four archives are about 3.6 to 4.0 MB each plus a few bytes of text, about
15 MB for the web image (`latest` is a symlink, no duplication).

`docker/Caddyfile` (`handle /bctl/*`, before the SPA fallback) serves them with `file_server` and no `try_files`:
a missing file is a real 404, not `index.html`. `*.tar.gz` is `application/gzip` (and skipped by `encode`),
`SHA256SUMS` and `VERSION` are `text/plain; charset=utf-8`, everything under `/bctl/` has `Cache-Control: no-cache`
(revalidated, so a new release shows at once; `file_server` answers with 304). `/install.sh` is unchanged: a static
file from `web/public/`, no cache header.

## Dry run

`.github/workflows/bctl-release-check.yml` (PRs, push to main) runs the same script with `v0.0.0-ci`, checks the
four archives, runs `sha256sum -c`, runs the linux/amd64 `bctl version`, tests `install.sh` against the archives
(`scripts/test-install.sh`) and shellchecks `web/public/install.sh` and `scripts/*.sh`. Nothing is published.
Locally:

```bash
scripts/build-bctl.sh v0.0.0-dev "$(git rev-parse HEAD)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" /tmp/bctl-dist
scripts/test-install.sh v0.0.0-dev /tmp/bctl-dist
```

`test-install.sh` stages the layout above and serves it with `python3 -m http.server`: latest via `VERSION`, a pinned
version, an unpublished version, an unreachable site, a non-version `VERSION`, a tampered `SHA256SUMS` and a
truncated script (each failure installs nothing).

## install.sh

Source: `web/public/install.sh`, served as a static file at `/install.sh` (Vite copies `public/` to `dist/`,
Caddy `file_server` serves existing files before the SPA fallback).

```bash
curl -fsSL https://ostrakon.dev/install.sh | sh
```

| Variable | Default | Role |
|----------|---------|------|
| `BCTL_VERSION` | `<base>/latest/VERSION` | tag to install, e.g. `v0.7.0` (only the deployed version is served) |
| `BCTL_INSTALL_DIR` | `$HOME/.local/bin` | target directory, no sudo |
| `BCTL_BASE_URL` | `https://ostrakon.dev/bctl` | root of the downloads: `<base>/<version>/<archive>`, `<base>/<version>/SHA256SUMS`, `<base>/latest/VERSION` (tests, mirrors) |

No GitHub call (no API, no release URL). POSIX sh, needs `curl` or `wget` and `sha256sum` or `shasum`. It checks the archive against `SHA256SUMS`
before extracting and prints the installed version.

## Version

`bctl version` prints the ldflags `Version`. When it is `dev` or empty (`go install`, `go build`), it falls back
to `runtime/debug.ReadBuildInfo` (module version, `vcs.revision`, `vcs.time`). `--output json` also reports
`commit` and `build_date`.

## go install caveat

The Go module is `github.com/hokanosekai/becounted/api` (it lives in `api/`). Go resolves `@vX.Y.Z` for a
subdirectory module only from tags named `api/vX.Y.Z`; the repo tags are plain `vX.Y.Z`. So
`go install github.com/hokanosekai/becounted/api/cmd/bctl@v0.7.0` does not resolve. Use `@main` or `@<commit>`; the binary is named `bctl`.
`install.sh` is the supported path. To support `@vX.Y.Z`, push an `api/vX.Y.Z` tag next to each release tag
(commented in `release.yml`, not done).

## Settings > About

The CLI block shows the install command (origin of the app, fallback `https://ostrakon.dev`) with a copy
button, direct download links to this site's archives (`/bctl/<version>/`, tagged builds only, built from the version the web bundle was built with) and a link to the in-app CLI guide (`/docs/guides/cli`, source `docs/guides/cli.md`).
