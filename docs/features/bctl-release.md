# bctl release and install (BEC-267)

`bctl` ships as prebuilt binaries on each GitHub release, installable without a Go toolchain.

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

## Dry run

`.github/workflows/bctl-release-check.yml` (PRs, push to main) runs the same script with `v0.0.0-ci`, checks the
four archives, runs `sha256sum -c`, runs the linux/amd64 `bctl version`, tests `install.sh` against the archives
(`scripts/test-install.sh`) and shellchecks `web/public/install.sh` and `scripts/*.sh`. Nothing is published.
Locally:

```bash
scripts/build-bctl.sh v0.0.0-dev "$(git rev-parse HEAD)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" /tmp/bctl-dist
scripts/test-install.sh v0.0.0-dev /tmp/bctl-dist
```

## install.sh

Source: `web/public/install.sh`, served as a static file at `/install.sh` (Vite copies `public/` to `dist/`,
Caddy `file_server` serves existing files before the SPA fallback).

```bash
curl -fsSL https://ostrakon.dev/install.sh | sh
```

| Variable | Default | Role |
|----------|---------|------|
| `BCTL_VERSION` | latest release | tag to install, e.g. `v0.7.0` |
| `BCTL_INSTALL_DIR` | `$HOME/.local/bin` | target directory, no sudo |
| `BCTL_BASE_URL` | GitHub release download URL of the version | where the archive and `SHA256SUMS` are fetched (tests) |

POSIX sh, needs `curl` or `wget` and `sha256sum` or `shasum`. It checks the archive against `SHA256SUMS`
before extracting and prints the installed version.

## Version

`bctl version` prints the ldflags `Version`. When it is `dev` or empty (`go install`, `go build`), it falls back
to `runtime/debug.ReadBuildInfo` (module version, `vcs.revision`, `vcs.time`). `--output json` also reports
`commit` and `build_date`.

## go install caveat

The Go module is `github.com/hokanosekai/becounted/api` (it lives in `api/`). Go resolves `@vX.Y.Z` for a
subdirectory module only from tags named `api/vX.Y.Z`; the repo tags are plain `vX.Y.Z`. So
`go install github.com/hokanosekai/becounted/api/cmd/cli@v0.7.0` does not resolve. Use `@main` or `@<commit>`.
The binary is named `cli` (last path element): rename it, or use `go build -o bctl ./cmd/cli`.
`install.sh` is the supported path. To support `@vX.Y.Z`, push an `api/vX.Y.Z` tag next to each release tag
(commented in `release.yml`, not done).

## Settings > About

The CLI block shows the install command (origin of the app, fallback `https://ostrakon.dev`) with a copy
button, a link to the latest release assets and a link to `docs/cli/bctl.md` on GitHub (until the in-app CLI
guide, BEC-268, exists).
