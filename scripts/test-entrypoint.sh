#!/usr/bin/env bash
# Test api/entrypoint.sh with a fake ostrakon-api binary. No database, no network.
#
#   scripts/test-entrypoint.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
script="$root/api/entrypoint.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

fails=0
ok() { echo "ok   - $1"; }
ko() { echo "FAIL - $1"; fails=$((fails + 1)); }
check() { # check <description> <command...>
  local d=$1
  shift
  if "$@"; then ok "$d"; else ko "$d"; fi
}

# Fake binary driven by $STUB: config check fails when $STUB/config_bad exists;
# db ping fails until it was called $STUB/ready_after times (never when absent
# and $STUB/never exists). Every call is appended to $STUB/calls.
cat > "$tmp/fake-api" <<'FAKE'
#!/bin/sh
echo "$*" >> "$STUB/calls"
case "$1 $2" in
  "config check")
    if [ -e "$STUB/config_bad" ]; then
      echo "Error: invalid configuration: auth.jwt_secret is a placeholder, set a real secret" >&2
      exit 1
    fi
    echo "Configuration is valid"
    ;;
  "db ping")
    n=$(($(cat "$STUB/pings" 2>/dev/null || echo 0) + 1))
    echo "$n" > "$STUB/pings"
    if [ -e "$STUB/never" ] || [ "$n" -le "$(cat "$STUB/fail_first" 2>/dev/null || echo 0)" ]; then
      echo "Error: database ping failed (db:5432): dial tcp: connection refused (attempt $n)" >&2
      exit 1
    fi
    echo "Database is ready"
    ;;
  "serve ") echo "serving" ;;
esac
exit 0
FAKE
chmod +x "$tmp/fake-api"

# entry <name>: runs the script, sets rc, output in $tmp/<name>/out
entry() {
  local n=$1
  rc=0
  STUB="$tmp/$n" OSTRAKON_API_BIN="$tmp/fake-api" OSTRAKON_DB_WAIT_INTERVAL=0.1 \
    OSTRAKON_DB_WAIT_TIMEOUT="${2:-60}" timeout 30 sh "$script" >"$tmp/$n/out" 2>&1 || rc=$?
}
called() { grep -qx "$2" "$tmp/$1/calls"; }
not_called() { ! grep -q "$2" "$tmp/$1/calls" 2>/dev/null; }

# 1. Invalid configuration: immediate failure, real message, no ping, no loop.
mkdir "$tmp/badconf"
touch "$tmp/badconf/config_bad"
entry badconf
check "bad config exits non-zero" test "$rc" -ne 0
check "bad config prints the real message" grep -q "auth.jwt_secret is a placeholder" "$tmp/badconf/out"
check "bad config never waits for the database" not_called badconf "db ping"
check "bad config never prints the misleading message" bash -c "! grep -qi 'unavailable' '$tmp/badconf/out'"

# 2. Database ready after 3 failed attempts: migrates then serves.
mkdir "$tmp/slow"
echo 3 > "$tmp/slow/fail_first"
entry slow
check "slow database ends with rc 0" test "$rc" -eq 0
check "slow database was pinged 4 times" test "$(cat "$tmp/slow/pings")" -eq 4
check "slow database prints waiting for database" grep -q "waiting for database" "$tmp/slow/out"
check "slow database runs migrate up" called slow "migrate up"
check "slow database starts serve" called slow "serve"

# 3. Database never ready: bounded wait, clear message with the last error.
mkdir "$tmp/never"
touch "$tmp/never/never"
start=$SECONDS
entry never 1
elapsed=$((SECONDS - start))
check "never ready exits 1" test "$rc" -eq 1
check "never ready stops within the bound" test "$elapsed" -le 5
check "never ready names the timeout" grep -q "database not reachable after 1s" "$tmp/never/out"
check "never ready shows the last connection error" grep -q "connection refused (attempt" "$tmp/never/out"
check "never ready does not migrate or serve" bash -c "! grep -qE 'migrate|serve' '$tmp/never/calls'"

# 4. Invalid timeout value: refused up front.
mkdir "$tmp/badtimeout"
entry badtimeout 12s
check "non numeric timeout exits non-zero" test "$rc" -ne 0
check "non numeric timeout is explained" grep -q "OSTRAKON_DB_WAIT_TIMEOUT must be a number" "$tmp/badtimeout/out"

if [ "$fails" -ne 0 ]; then
  echo "$fails check(s) failed"
  exit 1
fi
echo "all checks passed"
