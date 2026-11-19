#!/usr/bin/env bash
# Test scripts/ci-green-gate.sh with a stubbed `gh`. No network.
#
#   scripts/test-ci-green-gate.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
script="$root/scripts/ci-green-gate.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
other=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
fails=0
ok() { echo "ok   - $1"; }
ko() { echo "FAIL - $1"; fails=$((fails + 1)); }
check() { # check <description> <command...>
  local d=$1
  shift
  if "$@"; then ok "$d"; else ko "$d"; fi
}

# Stub gh: `run list` prints $STUB/list.<n> (n = call count, the last file repeats),
# `run view` prints $STUB/jobs. Every `run list` arg is logged to $STUB/args.
mkdir -p "$tmp/bin"
cat > "$tmp/bin/gh" <<'STUB'
#!/usr/bin/env bash
case "$1 $2" in
  "run list")
    echo "$*" >> "$STUB/args"
    n=$(($(cat "$STUB/n" 2>/dev/null || echo 0) + 1))
    echo "$n" > "$STUB/n"
    f="$STUB/list.$n"
    [ -e "$f" ] || f=$(ls "$STUB"/list.* | sort -V | tail -1)
    cat "$f"
    ;;
  "run view") cat "$STUB/jobs" ;;
  *) echo "unexpected gh $*" >&2; exit 2 ;;
esac
STUB
chmod +x "$tmp/bin/gh"

# gate <name>: runs the script with the stub, sets rc, output in $tmp/<name>/out
gate() {
  local n=$1
  rc=0
  STUB="$tmp/$n" PATH="$tmp/bin:$PATH" CI_GATE_ATTEMPTS=3 CI_GATE_SLEEP=0 \
    "$script" o/r "$sha" >"$tmp/$n/out" 2>&1 || rc=$?
}
# run <status> <conclusion|null> [sha] [id]
run() { printf '{"databaseId":%s,"headSha":"%s","status":"%s","conclusion":%s}' "${4:-1}" "${3:-$sha}" "$1" "$([ "$2" = null ] && echo null || echo "\"$2\"")"; }
mk() { mkdir -p "$tmp/$1"; echo '{"jobs":[]}' > "$tmp/$1/jobs"; }
green_jobs() { echo 3 > "$tmp/$1/jobs"; }

echo "== 1. green run found (even with a failed one next to it)"
mk s1
echo "[$(run completed failure "$sha" 1),$(run completed success "$sha" 2)]" > "$tmp/s1/list.1"
green_jobs s1
gate s1
check "exit 0" [ "$rc" -eq 0 ]
check "green run reported" grep -q "CI run 2 is green" "$tmp/s1/out"
# shellcheck disable=SC2016 # $1 is expanded by the inner bash, not here
check "no status=success filter" bash -c '! grep -q -- "--status" "$1"' _ "$tmp/s1/args"
check "one listing only" [ "$(cat "$tmp/s1/n")" -eq 1 ]

echo "== 2. only a failed run"
mk s2
echo "[$(run completed failure "$sha" 7)]" > "$tmp/s2/list.1"
green_jobs s2
gate s2
check "non-zero exit" [ "$rc" -ne 0 ]
check "runs listed with conclusion" grep -q "run 7: status=completed conclusion=failure" "$tmp/s2/out"
check "polled every attempt" [ "$(cat "$tmp/s2/n")" -eq 3 ]

echo "== 3. no run"
mk s3
echo "[]" > "$tmp/s3/list.1"
gate s3
check "non-zero exit" [ "$rc" -ne 0 ]
check "none reported" grep -q "none" "$tmp/s3/out"

echo "== 4. green run on another sha is ignored"
mk s4
echo "[$(run completed success "$other" 9)]" > "$tmp/s4/list.1"
green_jobs s4
gate s4
check "non-zero exit" [ "$rc" -ne 0 ]

echo "== 5. in progress, then success"
mk s5
echo "[$(run in_progress null "$sha" 5)]" > "$tmp/s5/list.1"
echo "[$(run completed success "$sha" 5)]" > "$tmp/s5/list.2"
green_jobs s5
gate s5
check "exit 0" [ "$rc" -eq 0 ]
check "waited once" grep -q "attempt 1/3" "$tmp/s5/out"
check "two listings" [ "$(cat "$tmp/s5/n")" -eq 2 ]

echo "== 6. in progress forever"
mk s6
echo "[$(run in_progress null "$sha" 5)]" > "$tmp/s6/list.1"
gate s6
check "non-zero exit" [ "$rc" -ne 0 ]
check "in-progress run listed" grep -q "run 5: status=in_progress conclusion=none" "$tmp/s6/out"

echo "== 7. green run but a job is not green"
mk s7
echo "[$(run completed success "$sha" 3)]" > "$tmp/s7/list.1"
echo 2 > "$tmp/s7/jobs"
gate s7
check "non-zero exit" [ "$rc" -ne 0 ]
check "job error reported" grep -q "missing a green" "$tmp/s7/out"

echo
if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed"
  exit 1
fi
echo "all checks passed"
