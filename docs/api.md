# API Overview

Swagger/OpenAPI docs served at `/swagger/` when the API is running.

## Base URL

```
http://localhost:3000/api/v1
```

## Endpoints

### Authentication
- `POST /api/v1/auth/register` — Register new account
- `POST /api/v1/auth/login` — Login
- `POST /api/v1/auth/refresh` — Refresh access token
- `GET /api/v1/auth/me` — Get current account info
- `POST /api/v1/auth/logout` — Logout current session
- `POST /api/v1/auth/logout-all` — Logout all sessions
- `POST /api/v1/auth/rotate` — Rotate credentials

### API Keys
- `GET /api/v1/keys` — List API keys
- `POST /api/v1/keys` — Create API key
- `DELETE /api/v1/keys/:id` — Revoke API key

### Triggers
- `GET /api/v1/triggers` — List triggers
- `POST /api/v1/triggers` — Create trigger
- `GET /api/v1/triggers/:id` — Get trigger
- `PATCH /api/v1/triggers/:id` — Update trigger
- `DELETE /api/v1/triggers/:id` — Delete trigger

### Events (nested under triggers)
- `POST /api/v1/triggers/:id/events` — Track single event
- `POST /api/v1/triggers/:id/events/batch` — Track multiple events
- `GET /api/v1/triggers/:id/stats` — Get event statistics

### SSE (Server-Sent Events)
- `GET /api/v1/events/stream` — Stream all events (authenticated)
- `GET /api/v1/events/stream/:id` — Stream events for specific trigger

### Trigger Sharing
- `POST /api/v1/triggers/:id/access` — Grant access to trigger
- `GET /api/v1/triggers/:id/access` — List access grants
- `DELETE /api/v1/triggers/:id/access/:accessId` — Revoke access
- `POST /api/v1/triggers/:id/invitations` — Create invitation
- `GET /api/v1/triggers/:id/invitations` — List invitations
- `DELETE /api/v1/triggers/:id/invitations/:invitationId` — Delete invitation
- `POST /api/v1/invitations/:token/accept` — Accept invitation

### Tenants
- `GET /api/v1/tenants` — List tenants
- `POST /api/v1/tenants` — Create tenant
- `GET /api/v1/tenants/:id` — Get tenant
- `PATCH /api/v1/tenants/:id` — Update tenant
- `DELETE /api/v1/tenants/:id` — Delete tenant
- `GET /api/v1/tenants/:id/members` — List members
- `PATCH /api/v1/tenants/:id/members/:mid` — Update member role
- `DELETE /api/v1/tenants/:id/members/:mid` — Remove member

### Public Endpoints (no auth, IP rate-limited)
- `GET /api/v1/public/triggers` — List public triggers
- `GET /api/v1/public/triggers/:id` — Get public trigger
- `GET /api/v1/public/triggers/:id/stats` — Get public trigger stats
- `POST /api/v1/public/triggers/:id/events` — Track event on public trigger
- `GET /api/v1/public/events/stream/:id` — Stream public trigger events

## Auth details

See [auth.md](./auth.md) for full specification: OSP flow, JWT structure, API key scopes, rate limiting.
