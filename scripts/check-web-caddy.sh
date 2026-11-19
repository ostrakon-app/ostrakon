#!/usr/bin/env bash
# Check the Caddyfile shipped in the web image (BEC-281), with NO mount: the file
# under test is the one COPY'd by web/Dockerfile.
#
#   scripts/check-web-caddy.sh <image>
#
# Checks: the file is in the image, `caddy validate` with TRUSTED_PROXIES unset and
# set (space-separated CIDRs), the SPA and /bctl/ are served, :9180/metrics answers,
# and the client IP seen by Caddy (access log) honours X-Forwarded-For only from a
# peer listed in TRUSTED_PROXIES, and credentials (headers, query, invitation path) never
# appear in clear in the logs (canary values). Needs docker, curl and jq. Used by bctl-site-check.yml.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 <image>" >&2
  exit 2
fi

image=$1
prefix="becounted-web-caddy-$$"
spoofed=203.0.113.9

fail() { echo "FAIL: $*" >&2; exit 1; }

cleanup() {
  docker rm -f "${prefix}-trusted" "${prefix}-untrusted" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# start <name> [docker run args...]: run the image detached, publish 80 and 9180 on
# loopback with random host ports, wait until it answers. Ports in $http_port and $metrics_port.
start() {
  local name=$1
  shift
  docker run -d --name "$name" -p 127.0.0.1::80 -p 127.0.0.1::9180 "$@" "$image" >/dev/null
  http_port=$(docker port "$name" 80/tcp | head -n 1 | sed 's/.*://')
  metrics_port=$(docker port "$name" 9180/tcp | head -n 1 | sed 's/.*://')
  for _ in $(seq 1 30); do
    if curl -fsS -o /dev/null "http://127.0.0.1:${http_port}/"; then
      return 0
    fi
    sleep 1
  done
  docker logs "$name" >&2
  fail "${name} did not come up"
}

# logged_client_ip <name>: client_ip of the last access log line for /api/ping, polled
# for a few seconds (the log is written after the response).
logged_client_ip() {
  local name=$1 ip=""
  for _ in $(seq 1 10); do
    ip=$(docker logs "$name" 2>&1 |
      jq -R -r 'fromjson? | select(.request.uri? == "/api/ping") | .request.client_ip' |
      tail -n 1)
    if [ -n "$ip" ]; then
      break
    fi
    sleep 1
  done
  echo "$ip"
}

echo "== the Caddyfile is in the image"
docker run --rm --entrypoint sh "$image" -c 'grep -q "handle /bctl/" /etc/caddy/Caddyfile' ||
  fail "/etc/caddy/Caddyfile in the image is not docker/Caddyfile"

echo "== caddy validate, TRUSTED_PROXIES unset, empty and with several CIDRs"
docker run --rm "$image" caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile ||
  fail "validate with TRUSTED_PROXIES unset"
docker run --rm -e TRUSTED_PROXIES= "$image" caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile ||
  fail "validate with TRUSTED_PROXIES empty"
docker run --rm -e "TRUSTED_PROXIES=172.16.0.0/12 10.0.0.0/8 192.0.2.20/32" "$image" \
  caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile ||
  fail "validate with several CIDRs"

gateway=$(docker network inspect bridge -f '{{(index .IPAM.Config 0).Gateway}}')
[ -n "$gateway" ] || fail "cannot find the docker bridge gateway"

echo "== untrusted: TRUSTED_PROXIES unset, the forwarded header is ignored"
start "${prefix}-untrusted"
http_code=$(curl -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:${http_port}/install.sh")
[ "$http_code" = 200 ] || fail "/install.sh: status ${http_code}"
http_code=$(curl -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:${http_port}/bctl/latest/VERSION")
[ "$http_code" = 200 ] || fail "/bctl/latest/VERSION: status ${http_code}"
http_code=$(curl -sS -o /dev/null -w '%{http_code}' "http://127.0.0.1:${http_port}/bctl/missing")
[ "$http_code" = 404 ] || fail "/bctl/missing: status ${http_code}, want 404"
body=$(curl -sS "http://127.0.0.1:${http_port}/")
case "$body" in
  *'<html'*) ;;
  *) fail "/: not the SPA" ;;
esac

metrics=$(curl -sS "http://127.0.0.1:${metrics_port}/metrics")
case "$metrics" in
  *caddy_http_*) ;;
  *) fail ":9180/metrics has no caddy_http_ metric" ;;
esac

# The upstream (api) does not exist here: 502 is expected and fine, the access log is what counts.
curl -sS -o /dev/null -H "X-Forwarded-For: ${spoofed}" "http://127.0.0.1:${http_port}/api/ping" || true
got=$(logged_client_ip "${prefix}-untrusted")
echo "client_ip without TRUSTED_PROXIES: ${got}"
[ "$got" != "$spoofed" ] || fail "X-Forwarded-For was honoured without TRUSTED_PROXIES"
[ "$got" = "$gateway" ] || fail "client_ip '${got}', want the bridge gateway ${gateway}"

echo "== redaction: no credential in clear in the access log (BEC-290)"
curl -sS -o /dev/null \
  -H "X-Api-Key: canary-apikey" \
  -H "Authorization: Bearer canary-bearer" \
  -H "Cookie: x=canary-cookie" \
  "http://127.0.0.1:${http_port}/api/redact?token=canary-token&access_token=canary-access&api_key=canary-qkey&keep=1" || true
curl -sS -o /dev/null -X POST "http://127.0.0.1:${http_port}/api/v1/invitations/canary-invite/accept" || true
line=""
for _ in $(seq 1 10); do
  line=$(docker logs "${prefix}-untrusted" 2>&1 |
    jq -c -R 'fromjson? | select(.request.uri? != null and (.request.uri | startswith("/api/redact")))' |
    tail -n 1)
  if [ -n "$line" ]; then
    break
  fi
  sleep 1
done
[ -n "$line" ] || fail "no access log line for /api/redact"
for field in method client_ip; do
  [ "$(printf '%s' "$line" | jq -r ".request.${field} // empty")" != "" ] || fail "access log lost request.${field}"
done
[ "$(printf '%s' "$line" | jq -r '.status // empty')" != "" ] || fail "access log lost status"
printf '%s' "$line" | jq -e '.request.uri | contains("keep=1")' >/dev/null || fail "access log lost the non-secret query"
logs=$(docker logs "${prefix}-untrusted" 2>&1)
case "$logs" in
  *canary*) fail "a canary credential is in clear in the container logs" ;;
esac
case "$logs" in
  *invitations/REDACTED*) ;;
  *) fail "the invitation token was not redacted from the path" ;;
esac

echo "== trusted: TRUSTED_PROXIES=${gateway}/32, the forwarded IP is used"
start "${prefix}-trusted" -e "TRUSTED_PROXIES=${gateway}/32"
curl -sS -o /dev/null -H "X-Forwarded-For: ${spoofed}" "http://127.0.0.1:${http_port}/api/ping" || true
got=$(logged_client_ip "${prefix}-trusted")
echo "client_ip with TRUSTED_PROXIES: ${got}"
[ "$got" = "$spoofed" ] || fail "client_ip '${got}', want ${spoofed} forwarded by the trusted peer"

echo "web caddy OK"
