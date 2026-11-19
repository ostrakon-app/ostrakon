# BeCounted — Documentation

## Getting started

- [Getting Started](./guides/getting-started.md) — onboarding & quickstart
- [Architecture](./architecture.md) — system design, hex archi, data flow
- [Configuration](./configuration.md) — env vars, config files, deployment

## Guides

- [Authentication](./guides/authentication.md) — OSP, JWT, refresh tokens
- [API Keys](./guides/api-keys.md) — create, manage, scope permissions
- [Triggers & Events](./guides/triggers.md) — create triggers, send events
- [Trigger Groups](./guides/groups.md) — organize triggers by project, team, environment
- [CLI (bctl)](./guides/cli.md) — curl and bctl side by side: install, API key, send events, hooks
- [Real-time Events](./guides/events.md) — SSE streaming
- [Troubleshooting](./guides/troubleshooting.md) — common errors and solutions

## API

Swagger/OpenAPI served at `/swagger/` (running server). See also:

- [Auth reference](./auth.md) — full auth spec: OSP flow, scopes, rate limiting, API keys
- [API overview](./api.md) — endpoint listing, project structure

## CLI

- [bctl](./cli/bctl.md) — terminal BeCounted client: install, auth, commands, hook mode, exit codes, config

## Features

- [Events id and cursor](./features/events-id-cursor.md) — `(time, id)` pagination cursor and its migration rollout
- [Release image gating](./features/release-image-gating.md) — API image pushed only after unit and integration tests, release timing, flaky job re-run (BEC-243)
- [Ingest durability](./features/ingest-durability.md) — what a `202` guarantees, loss window on crash, full buffer, the three loss metrics (BEC-246)
- [bctl release and install](./features/bctl-release.md) — release archives, `install.sh`, dry run, version fallback, `go install` tag caveat (BEC-267)
- [Build info](./features/build-info.md) — version, commit and build date injected into both images, `GET /system/info` (BEC-259)
- [Metrics](./features/metrics.md) — every Prometheus metric: name, type, labels and their values, collection interval, cardinality rule (BEC-257)
- [Orphan audit](./features/orphan-audit.md) — `api audit orphans`: list and delete triggers and groups of deleted organizations (BEC-178)

- [Command Palette](./features/command-palette.md)
- [Trigger Groups](./features/trigger-groups.md)
- [Dashboard](./features/dashboard.md)
- [Pane breakdown](./features/pane-breakdown.md) — exact pane figures from `GET /events/breakdown` (BEC-229)
- [Pane order and width](./features/pane-layout.md) — drag and drop reorder, half/full width, `PUT .../panes/order` (BEC-234)
- [Events hourly aggregate](./features/events-hourly-aggregate.md) — continuous aggregate behind the hour and weekday breakdowns, refresh on deletes (BEC-231)
- [bctl CLI](./features/bctl.md)
- [Tracking Plan](./features/tracking-plan.md) — Umami analytics events

## Archive

Historical plans, design docs, and external references.

- [API plans](./archive/api/) — plan v1 → v3, implementation checklist
- [Web redesign](./archive/web/) — redesign plans A/B/C, external articles
- [Feature plans](./archive/) — trigger groups, dashboard, bctl initial plans
