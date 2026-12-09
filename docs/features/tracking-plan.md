# Tracking Plan: ostrakon-web (Umami v3)

Umami self-hosted: `analytics.example.com`
Website ID: `00000000-0000-4000-8000-00000000a001`

## Config

| Feature | Enabled | Justification |
|---------|---------|---------------|
| Web Vitals (`data-performance`) | yes | Free LCP/FID/CLS baseline |
| Session Replay | no | Auth app + client data — privacy risk too high |
| identify() | no | Privacy-first, no user identification |

## Runtime injection

Script tag with `__UMAMI_SRC__` / `__UMAMI_ID__` placeholders in `index.html`.
`docker-entrypoint.sh` seds placeholders at container start. If env unset, line is removed.

## Events

| Event | Trigger | Properties | Method | Product question |
|-------|---------|------------|--------|-----------------|
| `signup` | Register success | — | programmatic | Account creation volume |
| `login` | Login success | — | programmatic | Retention signal |
| `logout` | Logout success | — | programmatic | Session duration (implicit) |
| `trigger-create` | Trigger created | `mode`, `public` | programmatic | Creation volume, mode popularity |
| `trigger-delete` | Trigger deleted | — | programmatic | Churn rate |
| `trigger-fire` | Manual fire success | — | programmatic | Manual fire adoption |
| `trigger-share` | Invitation created | — | programmatic | Sharing / virality |
| `group-create` | Group created | — | programmatic | Group adoption |
| `api-key-create` | API key created | `scope` | programmatic | API vs UI usage |
| `password-change` | Password changed | none | programmatic | Security hygiene |
| `invitation-accept` | Invitation accepted | — | programmatic | Invitation funnel completion |
| `theme-change` | Theme selected | `theme` | programmatic | Theme popularity |
| `lang-change` | Language switched | `to` | programmatic | FR/EN ratio |
| `explore-search` | Search in Explore (debounced) | — | programmatic | Discovery usage |
| `cmd-palette-open` | Cmd+K fired | — | programmatic | Power user signal |
| `cta-get-started` | Guest header "Get Started" click | — | data-umami-event | Guest → signup conversion |
| `cta-sign-in` | Guest header "Sign In" click | — | data-umami-event | Returning user signal |
| `time-range-change` | Time range selector | `range` | programmatic | Preferred analysis window |
| `chart-type-change` | Chart type toggle | `type` | programmatic | Viz preference |

## Not tracked (and why)

- **Pageviews** — auto-tracked by Umami script (SPA hash router compatible)
- **Trigger/event content, metadata, IDs** — PII / client data
- **User IDs, usernames, emails, passwords**: privacy-first
- **API errors** — monitoring concern (Gatus/logs), not product analytics
- **Internal navigation** — covered by pageviews
