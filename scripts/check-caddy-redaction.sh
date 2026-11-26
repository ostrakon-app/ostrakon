#!/usr/bin/env bash
# Check that the credential redaction snippet of the two Caddyfiles is the same (BEC-329).
#
#   scripts/check-caddy-redaction.sh
#
# docker/Caddyfile and deploy/selfhost/Caddyfile each carry a `(redact_log)` snippet between
#   # BEGIN redact_log (synced, scripts/check-caddy-redaction.sh)
#   # END redact_log
# The markers are comments, Caddy ignores them. The two blocks are compared with comment and blank
# lines dropped (docker/Caddyfile explains the snippet inline, the self-host one does not).
#
# Exit codes: 0 same, 1 different (unified diff on stdout), 2 marker missing or file unreadable.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
files=(docker/Caddyfile deploy/selfhost/Caddyfile)

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

extract() { # extract <relative file> <output file>
  local file="$1" out="$2" begin end
  [ -r "$root/$file" ] || { echo "error: cannot read $file" >&2; exit 2; }
  begin="$(grep -c '^# BEGIN redact_log' "$root/$file" || true)"
  end="$(grep -c '^# END redact_log' "$root/$file" || true)"
  if [ "$begin" -ne 1 ] || [ "$end" -ne 1 ]; then
    echo "error: $file needs exactly one '# BEGIN redact_log' and one '# END redact_log' marker (found $begin and $end)" >&2
    exit 2
  fi
  awk '/^# BEGIN redact_log/ {on=1; next} /^# END redact_log/ {on=0} on' "$root/$file" \
    | grep -Ev '^[[:space:]]*(#|$)' >"$out" || true
  if [ ! -s "$out" ]; then
    echo "error: $file: the redact_log markers are out of order or enclose nothing" >&2
    exit 2
  fi
}

extract "${files[0]}" "$tmp/a"
extract "${files[1]}" "$tmp/b"

if ! diff -u --label "${files[0]}" --label "${files[1]}" "$tmp/a" "$tmp/b"; then
  echo "error: the redact_log snippet differs between ${files[0]} and ${files[1]}" >&2
  exit 1
fi
echo "redact_log is identical in ${files[0]} and ${files[1]}"
