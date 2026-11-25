#!/bin/sh
set -e

# OSTRAKON_API_BIN         binary to run (default ./ostrakon-api)
# OSTRAKON_DB_WAIT_TIMEOUT seconds to wait for the database (default 60)
# OSTRAKON_DB_WAIT_INTERVAL seconds between two attempts (default 2)
bin=${OSTRAKON_API_BIN:-./ostrakon-api}
timeout=${OSTRAKON_DB_WAIT_TIMEOUT:-60}
interval=${OSTRAKON_DB_WAIT_INTERVAL:-2}

case $timeout in
  '' | *[!0-9]*)
    echo "OSTRAKON_DB_WAIT_TIMEOUT must be a number of seconds, got: $timeout" >&2
    exit 1
    ;;
esac

# A configuration error is not a database that is not ready: check the
# configuration first and stop at once with the real message.
echo "==> Checking configuration..."
"$bin" config check

echo "==> Waiting for the database (up to ${timeout}s)..."
start=$(date +%s)
until last=$("$bin" db ping 2>&1); do
  waited=$(($(date +%s) - start))
  if [ "$waited" -ge "$timeout" ]; then
    echo "database not reachable after ${timeout}s: $last" >&2
    exit 1
  fi
  echo "waiting for database..."
  sleep "$interval"
done
echo "$last"

"$bin" migrate status

echo "==> Running database migrations..."
"$bin" migrate up

echo "==> Starting application..."
exec "$bin" serve
