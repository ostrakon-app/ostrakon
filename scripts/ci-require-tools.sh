#!/usr/bin/env bash
# Fail fast when a tool a CI job needs is missing from the runner (docs/ci.md).
#
#   scripts/ci-require-tools.sh <tool>...
#
# Self-hosted runners do not come with the hosted image's tools. Without this the
# job dies mid-way with "command not found"; here it names every missing tool at once.
# `cc` is satisfied by cc, gcc or clang (cgo, needed by `go test -race`).
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "usage: $0 <tool>..." >&2
  exit 2
fi

missing=()
for tool in "$@"; do
  case "$tool" in
    cc)
      command -v cc >/dev/null 2>&1 || command -v gcc >/dev/null 2>&1 \
        || command -v clang >/dev/null 2>&1 || missing+=("cc (gcc/clang)")
      ;;
    *)
      command -v "$tool" >/dev/null 2>&1 || missing+=("$tool")
      ;;
  esac
done

if [ "${#missing[@]}" -gt 0 ]; then
  echo "::error::runner is missing: ${missing[*]} (see 'Runner requirements' in docs/ci.md)"
  exit 1
fi
echo "tools OK: $*"
