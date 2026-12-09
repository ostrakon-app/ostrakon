# Log redaction (BEC-290)

Credentials never reach a log line in clear. Caddy (access log and runtime logs, `redact_log`
snippet in `docker/Caddyfile`) and the API (`requestLogger`, `api/internal/adapter/api/router.go`)
log method, path, status, duration and client IP, and redact:

- Headers: `X-Api-Key`, `Authorization`, `Proxy-Authorization`, `Cookie` (request), `Set-Cookie` (response), replaced by `REDACTED` in Caddy and never logged by the API.
- Query: `token` (SSE stream JWT), `access_token`, `api_key`, replaced by `REDACTED` in Caddy; the API never logs the query string.
- Path: the invitation token of `/invitations/<token>` becomes `/invitations/REDACTED` in both.
- Request bodies (password, refresh token) are never logged.

`deploy/selfhost/Caddyfile` carries the same `redact_log` snippet, and `scripts/check-caddy-redaction.sh` (CI: `release-script-check.yml`, and `make test-scripts`) fails when the two copies differ.

`scripts/check-web-caddy.sh` (canary values) and `TestRequestLoggerNeverWritesCredentials` guard this.
