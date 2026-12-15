# Authentication & Authorization

This document describes the authentication flow, permissions system, and API key management in Ostrakon.

## Table of Contents

- [Overview](#overview)
- [Account Registration](#account-registration)
- [Authentication Methods](#authentication-methods)
  - [JWT Authentication (Interactive Sessions)](#jwt-authentication-interactive-sessions)
  - [API Key Authentication (Programmatic Access)](#api-key-authentication-programmatic-access)
- [Scopes and Permissions](#scopes-and-permissions)
- [Plan Tiers](#plan-tiers)
- [Rate Limiting](#rate-limiting)
- [Security Considerations](#security-considerations)
- [API Reference](#api-reference)

---

## Overview

Ostrakon uses a **dual authentication system**:

| Method | Use Case | Access Level | Header |
|--------|----------|--------------|--------|
| **JWT** | Interactive sessions, full account management | Full access | `Authorization: Bearer <token>` |
| **API Key** | Programmatic access, integrations | Scope-restricted | `X-API-Key: sk_...` |

**Key Characteristics:**
- **Username/email + password**: Standard password authentication hashed with Argon2id (no SMTP required)
- **Short-lived access tokens**: 15-minute expiry for security
- **Long-lived refresh tokens**: 7-day expiry for convenience
- **Scoped API keys**: Fine-grained access control for integrations

---

## Account Registration

### Credentials & Validation

Accounts register with a `username`, `email`, and `password`:

- `username`: 3 to 32 characters, lowercase `[a-z0-9._-]`, starts and ends with `[a-z0-9]`, never contains `@`
- `email`: valid bare email address, max 254 characters (normalized to lowercase)
- `password`: 10 to 128 bytes (UTF-8 allowed, not trimmed)

### Registration Flow

```
POST /api/v1/auth/register
```

**Request:**
```json
{
  "username": "alice",
  "email": "alice@example.com",
  "password": "correct-horse-battery-staple"
}
```

**Response (`201 Created`):**
```json
{
  "account_id": "550e8400-e29b-41d4-a716-446655440000",
  "username": "alice",
  "email": "alice@example.com",
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "x9y8z7w6v5u4t3s2r1q0...",
  "expires_in": 900
}
```

Registration also sets the HttpOnly refresh cookie and logs the account in immediately.

A taken email answers `409 registration_conflict` ("an account cannot be created with these details"),
and a taken username answers `409 username_taken` (usernames are public). When both are taken the
answer is `username_taken`. This removes the explicit "email taken" label, but it does not make email
existence unknowable: a fresh username still gives `201` for a free email and `409` for a taken one, so
the email remains inferable. The registration rate limit (5 per hour per source) is the mitigation. A
full fix needs email verification, which is not implemented.

---

## Authentication Methods

### JWT Authentication (Interactive Sessions)

JWT authentication provides full access to your account and is intended for interactive use.

#### Login

```
POST /api/v1/auth/login
```

`identifier` accepts either the account's `username` or `email`.

**Request:**
```json
{
  "identifier": "alice",
  "password": "correct-horse-battery-staple"
}
```

**Response:**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "x9y8z7w6v5u4t3s2r1q0...",
  "expires_in": 900
}
```

| Field | Description |
|-------|-------------|
| `access_token` | JWT for API requests (15 min expiry) |
| `refresh_token` | Token to obtain new access tokens (7 day expiry) |
| `expires_in` | Access token lifetime in seconds |

#### Using JWT Tokens

Include the access token in the `Authorization` header:

```bash
curl -X GET https://ostrakon.example.com/api/v1/triggers \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIs..."
```

#### Token Refresh

When your access token expires, use the refresh token to obtain a new one:

Refresh tokens are single-use: every refresh rotates the token, and replaying an already-rotated token revokes the whole session (reuse detection). Exception: a replay within `auth.refresh_reuse_grace` (default 10s, `0` disables) of the rotation, while the successor token is still valid and the session is not revoked, is treated as a concurrent refresh (two tabs, a retry). It returns a new `access_token` only, with no `refresh_token` and no cookie; the caller keeps the successor issued by the first response. The grace never mints a refresh token.

```
POST /api/v1/auth/refresh
```

**Request:**
```json
{
  "refresh_token": "x9y8z7w6v5u4t3s2r1q0..."
}
```

**Response:**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "x9y8z7w6v5u4t3s2r1q0...",
  "expires_in": 900
}
```

#### Logout

Invalidate a specific refresh token:

```
POST /api/v1/auth/logout
Authorization: Bearer <access_token>
```

**Request:**
```json
{
  "refresh_token": "x9y8z7w6v5u4t3s2r1q0..."
}
```

#### Password Change

Change the account password and revoke **all** refresh tokens:

```
POST /api/v1/auth/password
Authorization: Bearer <access_token>
```

**Request:**
```json
{
  "current_password": "correct-horse-battery-staple",
  "new_password": "new-strong-password-here"
}
```

**Response (`200 OK`):**
```json
{
  "status": "ok"
}
```

**Note:** This revokes all refresh tokens and active sessions, and the access tokens issued for those sessions stop working immediately (`401`), see [Access token revocation](#access-token-revocation).

#### Access token revocation

An access token carries the id of its session (the refresh token family) in the `sid` claim. When a session is revoked, the API writes a Redis key `revoked:sid:<sid>` that lives as long as an access token (15 minutes), and the auth middleware answers `401 invalid token` to any access token whose `sid` is in it. This covers password change, setting a first password, `POST /auth/logout-all`, `POST /auth/logout`, `DELETE /auth/sessions/:id` and refresh token reuse detection. Account deletion uses its own account-wide denylist. The check costs one Redis `EXISTS` per JWT request and no database lookup. Access tokens without `sid` (issued before it existed) are not covered and expire within 15 minutes.

An open SSE stream (`/events/stream?token=`) is authenticated at connect only: it outlives a revoked session until the client disconnects.

**Redis outage:** the check fails open. If Redis cannot be reached, the token is accepted and an error is logged, because Redis is not a hard dependency of authenticated requests (rate limiting degrades without it, refresh reads PostgreSQL). A revoked access token can then live until its expiry, 15 minutes at most. Revocation writes are best-effort for the same reason: the refresh tokens and session rows are already revoked when the write fails.

#### Admin Credential Recovery

There is no SMTP password reset flow. Self-host administrators can set or reset an account's credentials from the host without passing the password in argv:

```bash
ostrakon-api set-credentials \
  --account-id <account-uuid> \
  --username <username> \
  --email <email>
```

The command reads the password from a masked TTY prompt, or from stdin when piped.

The command also ends every session of the account, like a password change: it deletes the refresh tokens, revokes the sessions and, when Redis is reachable, denies their access tokens (Redis key `revoked:sid:<family>`, the refresh token family being the `sid` claim). It prints how many sessions and refresh token families it revoked, so it can be used to recover a compromised account.

The revocation runs on every invocation, including one that changes nothing because the credentials already match: if a run fails to revoke, rerun the same command. `--keep-sessions` skips the revocation.

If Redis is unreachable, or a denial fails, the command warns and the sessions are still revoked in the database, but access tokens already issued stay valid until they expire (15 minutes at most).

#### OIDC Login

Users can also log in, and link their account, through an OpenID Connect provider configured by the instance
administrator. Linking and unlinking live in Settings > Security. An account without a password confirms sensitive
actions with a fresh login at a linked provider (step-up, 5 minutes); the API answers `403 stepup_required` until
then. Setup and rules are in [Configuration: OIDC login](./configuration.md#oidc-login).

#### CLI login (device code)

A terminal without a browser, or an SSO-only account, can log the CLI in through a device code (RFC 8628 style). It
needs Redis and `auth.oidc.redirect_base_url` (the public URL of the instance); otherwise `POST /auth/device/code`
answers `404 device_flow_disabled`. Any logged-in account can approve, with or without a password.

1. The CLI calls `POST /api/v1/auth/device/code` and gets a `device_code` (secret, kept by the CLI), a `user_code`
   shown as `WDJB-MJHT` (8 letters from `BCDFGHJKLMNPQRSTVWXZ`), the `verification_uri` (`<base>/#/device`), `expires_in`
   (600 s) and `interval` (5 s). There is no link that carries the code: nothing pre-fills it.
2. The person opens the page, signs in if needed (they come back to the page after the login), copies the code from
   their own terminal and pastes it (lower case, spaces and the hyphen are accepted), then checks the details: the client (`ostra CLI`), the IP and user
   agent that asked, how long ago, and their own IP to compare. They approve only if they just ran the login
   themselves. Ostrakon never asks anyone to type a code received from someone else.
3. The CLI polls `POST /api/v1/auth/device/token` `{"device_code": "..."}` every `interval` seconds. Until the
   decision the answer is `400` with `authorization_pending`; `slow_down` means poll slower (add 5 s);
   `expired_token` (also for a code already collected) and `access_denied` end the flow. On approval it returns the
   same tokens as `POST /auth/login` (no cookie), in a session of its own that carries the CLI's IP and user agent.
   The login history records a `login` event with `method: device`.

Approving or denying (`POST /auth/device/approve` and `/deny` `{"user_code": "..."}`, `/auth/device/lookup` to read
the request first) needs the access token and the refresh cookie of the same live session, so a stolen access token
alone is not enough. Both codes are stored hashed and expire after 10 minutes, a decision is single, and lookups,
approvals and denials are rate limited per account and per IP (a spent budget answers `429`). If Redis is
unreachable, every device route answers `503`.

Things to know:

- The minted session carries the IP and user agent of the polling client (the CLI), not of the browser that
  approved. The sessions list labels it `ostra CLI` only when the CLI sends `User-Agent: ostra/<version> (...)`,
  which the ostra release that adds `--device` does; otherwise the raw user agent is shown.
- The per-IP budget (30 attempts per 10 minutes) is shared by everyone behind the same address (NAT, office,
  campus). Several people confirming logins at once from one network can hit `429` for a few minutes.
- Residual phishing risk: an attacker can start a device login and trick the victim into pasting the attacker's code
  on the page. There are no pre-filled links, so the code must be copied by hand from a terminal the user believes
  is theirs. Mitigations: the page never approves by itself, it warns to approve only a login you just started, and
  it shows the requesting IP next to the viewer's own IP so a mismatch is visible. A user who approves anyway gives
  the attacker a session; it shows in Settings > Sessions and can be revoked there.
- If the session cannot be minted at poll time (for example a database error), the approval is kept and the next
  poll retries; a grant is collected once.

#### CLI login (loopback)

An SSO-only account has no password for `POST /auth/login`, so the `ostra` CLI signs in through the API with a
loopback redirect (RFC 8252) and PKCE S256 between the CLI and the API. The API stays the only client of the
identity provider: its tokens never reach the CLI, which only gets an Ostrakon session (access token and refresh
token, the same body as `POST /auth/login`). The provider needs no extra redirect URL, the CLI flow comes back on
the same `/api/v1/auth/oidc/<id>/callback`.

1. The CLI listens on `127.0.0.1` (or `[::1]`) on a free port, creates a random `code_verifier`, its S256
   `code_challenge` and a random `state`, and opens in the browser
   `GET /api/v1/auth/oidc/<id>/cli/start?redirect_uri=http://127.0.0.1:<port>/&code_challenge=<c>&code_challenge_method=S256&state=<s>`.
2. The API validates the request, then redirects to the provider like a browser login. A bad request is a `400`
   `invalid_request` in JSON, no redirect. The rules: `redirect_uri` is `http` on exactly `127.0.0.1` or `[::1]`
   (not `localhost`), with a port from 1 to 65535, the path `/`, and no userinfo, query or fragment;
   `code_challenge_method` is `S256` (`plain` is refused) and `code_challenge` is 43 base64url characters;
   `state` is 16 to 128 URL-safe characters.
3. After the provider call, the API resolves the account (signup included) but makes no code yet. It stores a
   pending approval in Redis (5 minutes), sets the HttpOnly cookie `os_oidc_cli_confirm` on the browser that ran
   the login, and redirects to the web app page `/cli/confirm?req=<id>`. That page says "Sign in the ostra CLI as
   <username>?" with the provider, the time and the warning "Only continue if you just ran ostra login on this
   computer". The browser has no Ostrakon session at that point, so these two routes use the cookie, not a JWT:
   `POST /auth/oidc/cli/confirm/lookup {req}` returns `{username, display_name, provider, client, created_at}`
   and consumes nothing; `POST /auth/oidc/cli/confirm {req, approve}` settles the request once and returns
   `{redirect}`, the CLI's loopback URL: `redirect_uri?code=<code>&state=<s>` on approve (the one-time code is
   created here only), `redirect_uri?error=access_denied&state=<s>` on cancel. The page navigates to it and the
   cookie is cleared. Both answer `404 cli_request_not_found` for an unknown, expired or already decided request
   or another browser's cookie, and `503 service_unavailable` when Redis is down.
   A failure at the provider (or a declined login there) skips the confirm page: the browser is redirected to
   `redirect_uri?error=<code>&state=<s>` directly (the codes of the web login, plus `access_denied`). This is the
   one redirect to a client-chosen target, and it only reaches the machine running the browser. The browser's own
   Ostrakon session is not read, replaced or revoked. A callback without a known flow (missing cookie, replay)
   goes to the web login error page.
4. The CLI checks `state`, then `POST /api/v1/auth/cli/token` with `{"code", "code_verifier", "redirect_uri"}`.
   It answers `200 {"access_token", "refresh_token", "expires_in"}`, `400 invalid_request` for a missing field,
   `400 invalid_grant` for an unknown, expired or used code, a wrong verifier, another `redirect_uri` or an
   account that is gone or pending deletion, and `503 service_unavailable` when Redis is down.

The flow has its own state cookie (`os_oidc_cli_state`), so starting a CLI login never replaces the state of a
browser login in progress.

Residual risk (RFC 8252): anyone can craft a link that starts a CLI flow toward a loopback port, and a hostile
local process listening on that port would receive the code. The confirmation step breaks the one-click version
of that attack: after the provider login the user still has to press Continue on a page that names the account
and warns to continue only after running `ostra login`. The page cannot prove that the user did run it. A user
who presses Continue on a link they did not start still hands the code to whoever listens on that port. The code
alone is not enough, the exchange needs the verifier of the link's `code_challenge`, but the party that built the
link has it, so against that party the confirmation is the only protection. The resulting login is recorded as
`client: ostra` in the login history and its session shows in the sessions list, so it can be spotted and
revoked. On a shared machine, prefer the device flow (`--device`).

An SSO signup through the CLI creates the account at callback time, even if the code is never exchanged or the
confirmation is cancelled.

The code is random, stored in Redis only as a SHA-256 hash, valid 60 seconds and spent by the first attempt,
right or wrong. The session lists the CLI's IP and `User-Agent`, and the login history records `oidc_login` or
`oidc_signup` with `client: ostra`.

#### JWT Token Structure

The JWT contains the following claims:

```json
{
  "account_id": "550e8400-e29b-41d4-a716-446655440000",
  "plan": "free",
  "exp": 1699999999,
  "iat": 1699999000
}
```

---

### API Key Authentication (Programmatic Access)

API keys provide scope-restricted access for integrations and automated systems.

#### Key Format

API keys follow this format:
```
sk_<32 random characters>
```

Example: `sk_a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6`

The visible ID (stored in database) is: `sk_a1b2c3d4` (first 8 chars)

#### Creating an API Key

```
POST /api/v1/keys
Authorization: Bearer <access_token>
```

**Request:**
```json
{
  "name": "Production Integration",
  "scopes": ["trigger:hit:*", "trigger:read:*"]
}
```

**Response:**
```json
{
  "id": "sk_a1b2c3d4",
  "key": "sk_a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6",
  "name": "Production Integration",
  "scopes": ["trigger:hit:*", "trigger:read:*"]
}
```

**Important:** The full `key` is only shown once at creation. Store it securely.

#### Using API Keys

Include the API key in the `X-API-Key` header:

```bash
curl -X POST https://ostrakon.example.com/api/v1/triggers/550e8400-e29b-41d4-a716-446655440000/events \
  -H "X-API-Key: sk_a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6" \
  -H "Content-Type: application/json" \
  -d '{"metadata": {"value": 1}}'
```

#### Listing API Keys

```
GET /api/v1/keys
Authorization: Bearer <access_token>
```

**Response:**
```json
[
  {
    "id": "sk_a1b2c3d4",
    "name": "Production Integration",
    "scopes": ["trigger:hit:*", "trigger:read:*"],
    "last_used_at": "2024-01-15T10:30:00Z",
    "created_at": "2024-01-01T00:00:00Z"
  }
]
```

#### Revoking an API Key

```
DELETE /api/v1/keys/:id
Authorization: Bearer <access_token>
```

Example: `DELETE /api/v1/keys/sk_a1b2c3d4`

---

## Scopes and Permissions

Scopes define what actions an API key can perform. JWT authentication has full access (no scope restrictions).

### Scope Format

Scopes follow the pattern: `<resource>:<action>:<target>`

| Component | Description | Examples |
|-----------|-------------|----------|
| `resource` | The type of resource | `trigger`, `group`, `key`, `tenant` |
| `action` | The operation to perform | `read`, `hit`, `write`, `manage` |
| `target` | Specific resource ID or `*` for all | `*`, `uuid-123` |

### Available Scopes

#### Trigger Scopes

| Scope | Description |
|-------|-------------|
| `trigger:read:*` | List and read all triggers (not their events or stats) |
| `trigger:read:<id>` | Read a specific trigger |
| `trigger:stats:*` | Read events, stats, metadata and SSE streams of all triggers (implies read) |
| `trigger:stats:<id>` | Same, for a specific trigger |
| `trigger:hit:*` | Send events to all triggers |
| `trigger:hit:<id>` | Send events to a specific trigger |
| `trigger:write:*`, `trigger:delete:*` | Valid scopes, but no route accepts them: `PATCH` and `DELETE` on a trigger need `trigger:manage` |
| `trigger:create:*` | Create triggers only (`POST /triggers`). Implies nothing else, wildcard target only |
| `trigger:manage:*` | Create, update, delete and share triggers (implies every `trigger:*` action, `hit` included) |

#### Group Scopes

| Scope | Description |
|-------|-------------|
| `group:read:*` | List and get group details |
| `group:write:*` | Update group settings (name, color, icon) |
| `group:delete:*` | Delete groups |
| `group:manage:*` | Create, update, and delete groups |
| `group:stats:*` | Access group aggregated stats |

#### Key Scopes

| Scope | Description |
|-------|-------------|
| `key:manage:*` | Valid scope, but `/keys` is JWT only: an API key cannot create, list or revoke keys |

#### Tenant Scopes

| Scope | Description |
|-------|-------------|
| `tenant:read:*` | Read tenant information |
| `tenant:write:*` | Modify tenant settings |
| `tenant:delete:*` | Delete a tenant |
| `tenant:admin:*` | Full administrative access to a tenant |
| `tenant:member:read:*` | Read members of a tenant |
| `tenant:member:write:*` | Invite and modify members of a tenant |
| `tenant:member:delete:*` | Remove members of a tenant |

### Scope Matching

Scopes support wildcard matching:

- `trigger:hit:*` matches `trigger:hit:abc123` (wildcard matches any ID)
- `trigger:hit:abc123` only matches that specific trigger
- `trigger:write` does not imply `trigger:hit`; only `trigger:manage` implies it

### Access Comparison

| Operation | JWT | API Key with `trigger:hit:*` | API Key with `trigger:hit:abc123` |
|-----------|-----|-------------------------------|-------------------------------------|
| Create trigger | Yes | No (needs `trigger:create:*` or `trigger:manage:*`) | No |
| Send events to any trigger | Yes | Yes | No |
| Send events to `abc123` | Yes | Yes | Yes |
| Read trigger stats | Yes | No (needs `trigger:stats:*`) | No |

### Minimum Scopes for Common Use Cases

| Use Case | Required Scopes |
|----------|-----------------|
| Send events to all triggers | `trigger:hit:*` |
| Send events to one trigger | `trigger:hit:<id>` |
| Read stats for all triggers | `trigger:stats:*` |
| Create triggers only | `trigger:create:*` |
| Full trigger management | `trigger:manage:*` |
| Manage groups | `group:manage:*` |
| Read group stats | `group:stats:*` |
| Manage API keys | JWT only (no scope opens `/keys`) |

---

## Plan Tiers

Accounts are assigned a plan tier that determines rate limits and resource quotas.

### Plan Comparison

| Feature | Free | Premium | Admin |
|---------|------|---------|-------|
| **Rate Limit (RPM)** | 60 | 3,000 | Unlimited |
| **Data Retention** | 7 days | 365 days | 10 years |
| **Max Triggers** | 5 | 100 | Unlimited |

### Checking Your Plan

```
GET /api/v1/auth/me
Authorization: Bearer <access_token>
```

**Response:**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "username": "alice",
  "email": "alice@example.com",
  "has_password": true,
  "plan": "free",
  "limits": {
    "rpm": 60,
    "retention_days": 7,
    "max_triggers": 5
  },
  "created_at": "2024-01-01T00:00:00Z"
}
```

---

## Rate Limiting

Rate limits are enforced per account based on the plan tier.

### Rate Limit Headers

Every response includes rate limit information:

| Header | Description |
|--------|-------------|
| `X-RateLimit-Limit` | Maximum requests per minute |
| `X-RateLimit-Remaining` | Requests remaining in current window |
| `X-RateLimit-Reset` | Unix timestamp when the limit resets |

### Example Response Headers

```
HTTP/1.1 200 OK
X-RateLimit-Limit: 60
X-RateLimit-Remaining: 45
X-RateLimit-Reset: 1699999999
```

### Rate Limit Exceeded

When rate limited, you'll receive:

```
HTTP/1.1 429 Too Many Requests
X-RateLimit-Limit: 120
X-RateLimit-Remaining: 0
X-RateLimit-Reset: 1699999999
X-RateLimit-Type: read
```

```json
{
  "error": "rate_limit_exceeded",
  "message": "read rate limit of 120 requests per minute exceeded"
}
```

There is no `Retry-After` header: wait until `X-RateLimit-Reset`.

---

## Security Considerations

### Password Security

- Passwords are hashed using **Argon2id** (memory-hard algorithm)
- Parameters: 64 MB memory, 3 iterations, parallelism of 2
- Constant-time verification against a dummy hash prevents user enumeration via login timing
- Resistant to GPU/ASIC attacks

### Token Storage

| Token Type | Storage Method |
|------------|----------------|
| Password | Argon2id hash |
| Refresh Token | SHA256 hash |
| API Key | SHA256 hash |

**Note:** Full secrets and tokens are never stored. Only hashes are kept in the database.

### Client-Side Security Best Practices

1. **Use a strong password**: Store it in a password manager and never commit credentials to version control
2. **Short-lived access tokens**: Use refresh flow instead of long-lived tokens
3. **Minimal API key scopes**: Only request scopes you need
4. **Rotate regularly**: Rotate passwords and API keys periodically
5. **Secure storage**: Use environment variables or secret managers

### API Key Security

```bash
# Good: Use environment variables
export OSTRAKON_API_KEY="sk_..."
curl -H "X-API-Key: $OSTRAKON_API_KEY" ...

# Bad: Hardcode in scripts
curl -H "X-API-Key: sk_a1b2c3d4..." ...  # Don't do this!
```

---

## API Reference

### Authentication Endpoints

| Method | Endpoint | Auth Required | Description |
|--------|----------|---------------|-------------|
| `POST` | `/api/v1/auth/register` | No | Create new account |
| `POST` | `/api/v1/auth/login` | No | Login with username or email and password |
| `POST` | `/api/v1/auth/refresh` | No | Refresh access token |
| `POST` | `/api/v1/auth/logout` | Yes (JWT) | Invalidate refresh token |
| `GET` | `/api/v1/auth/me` | Yes (JWT/API Key) | Get account info |
| `POST` | `/api/v1/auth/password` | Yes (JWT) | Change password |

### API Key Endpoints

| Method | Endpoint | Auth Required | Description |
|--------|----------|---------------|-------------|
| `GET` | `/api/v1/keys` | Yes (JWT) | List API keys |
| `POST` | `/api/v1/keys` | Yes (JWT) | Create API key |
| `DELETE` | `/api/v1/keys/:id` | Yes (JWT) | Revoke API key |

### Protected Resource Endpoints

| Method | Endpoint | Required Scope | Description |
|--------|----------|----------------|-------------|
| `GET` | `/api/v1/triggers` | Any auth | List triggers |
| `POST` | `/api/v1/triggers` | `trigger:create:*` or `trigger:manage:*` | Create trigger |
| `GET` | `/api/v1/triggers/:id` | Any auth | Get trigger |
| `PATCH` | `/api/v1/triggers/:id` | `trigger:manage:*` | Update trigger |
| `DELETE` | `/api/v1/triggers/:id` | `trigger:manage:*` | Delete trigger |
| `POST` | `/api/v1/triggers/:id/events` | `trigger:hit:{id}` | Create event |
| `POST` | `/api/v1/triggers/:id/events/batch` | `trigger:hit:{id}` | Create events in batch |
| `GET` | `/api/v1/triggers/:id/stats` | `trigger:read:{id}` | Get statistics |

### Error Responses

| Status Code | Error | Description |
|-------------|-------|-------------|
| `401` | `unauthorized` | No valid authentication provided |
| `403` | `forbidden` | Insufficient permissions/scopes |
| `429` | `rate_limit_exceeded` | Too many requests |

---

## Quick Start Examples

### Complete Registration and Login Flow

```bash
# 1. Register (returns tokens immediately)
RESPONSE=$(curl -s -X POST https://ostrakon.example.com/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"username": "alice", "email": "alice@example.com", "password": "correct-horse-battery-staple"}')
ACCESS_TOKEN=$(echo "$RESPONSE" | jq -r '.access_token')
REFRESH_TOKEN=$(echo "$RESPONSE" | jq -r '.refresh_token')

# 2. Login later (with username or email)
TOKENS=$(curl -s -X POST https://ostrakon.example.com/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"identifier": "alice", "password": "correct-horse-battery-staple"}')
ACCESS_TOKEN=$(echo "$TOKENS" | jq -r '.access_token')
REFRESH_TOKEN=$(echo "$TOKENS" | jq -r '.refresh_token')

# 3. Use access token
curl -s https://ostrakon.example.com/api/v1/auth/me \
  -H "Authorization: Bearer $ACCESS_TOKEN"
```

### Creating and Using an API Key

```bash
# 1. Create API key (requires JWT auth)
KEY_RESPONSE=$(curl -s -X POST https://ostrakon.example.com/api/v1/keys \
  -H "Authorization: Bearer $ACCESS_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name": "My Integration", "scopes": ["trigger:hit:*"]}')
API_KEY=$(echo $KEY_RESPONSE | jq -r '.key')

# 2. Use API key
curl -s -X POST https://ostrakon.example.com/api/v1/triggers/$TRIGGER_ID/events \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"metadata": {"value": 1}}'
```

---

## Related Files

For implementation details, see:

- [internal/adapter/api/handler/auth.go](../api/internal/adapter/api/handler/auth.go) - Auth handlers
- [internal/adapter/api/handler/apikey.go](../api/internal/adapter/api/handler/apikey.go) - API key handlers
- [internal/adapter/api/middleware/auth.go](../api/internal/adapter/api/middleware/auth.go) - Auth middleware
- [internal/core/service/auth.go](../api/internal/core/service/auth.go) - Auth service
- [internal/core/domain/scope.go](../api/internal/core/domain/scope.go) - Scope definitions
- [internal/core/domain/plan.go](../api/internal/core/domain/plan.go) - Plan tiers
