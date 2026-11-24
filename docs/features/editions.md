# Editions: community and saas (BEC-316)

One binary and one web bundle serve the hosted service and the self-hosted one. Only the configuration tells them
apart. The community edition has no crippled feature: it runs the same code, with the plan limits and quotas switched
off.

## Configuration

| Key | Values | Default |
|-----|--------|---------|
| `edition` | `community`, `saas` | `community` |
| `plans.enabled` | `true`, `false`, unset | unset |

`plans.enabled` unset follows the edition (`community`: off, `saas`: on). An explicit value always wins. Details,
env vars and prod notes: [Configuration](../configuration.md#edition-and-plans-bec-316). The effective values are
returned by `GET /api/v1/system/info` as `edition` and `plans_enabled`.

## What "plans disabled" lifts

Every place that read a plan (`domain/plan.go`) is switched in `serve.go`, once, from `cfg.PlansEnabled()`. Services
default to plans enforced, so a missing wiring fails safe for the hosted service.

| Enforcement point | With plans enabled | With plans disabled |
|-------------------|--------------------|---------------------|
| Triggers per account (`TriggerService.Create`, `Account.CanCreateTrigger`) | `MaxTriggers` of the plan | no limit |
| Triggers per tenant (`TriggerService.Create`, `Tenant.CanCreateTrigger`) | `MaxTriggers` of the tenant plan | no limit |
| Tenants per account (`TenantService.Create`, `Account.CanCreateTenant`) | `MaxTenants` of the plan | no limit |
| Public event quota per trigger (`service/event_quota.go`, all ingest routes, anonymous and authenticated, single and batch) | hourly and daily limits of the trigger | not applied, the counter is not touched |
| Event retention (`domain.NewEvent`, via `EventService.newEvent`) | `expires_at` from the owner plan | `expires_at` is `9999-12-31`, the retention worker never purges them |
| Rate limits per account (`RateLimiter.Middleware`, `StatsMiddleware`, `IngestMiddleware`) | `ReadRPM`, `WriteRPM`, `StatsRPM`, `IngestRPM` | passes, no `X-RateLimit-*` headers |
| `GET /account/usage` maxima (`AuthService.GetUsage`) | plan maxima | `0` (the existing "unlimited" value) |
| `GET /auth/me` `limits` | plan limits | unlimited: `rpm` 0, `max_triggers` 0, `is_unlimited` true, `retention` `unlimited` |

Not plan limits, so unchanged: the per-IP limiter of the public routes (abuse protection), the export and scoped
listing concurrency limits, the stats timeout, the buffer. Quotas set by an owner on a trigger stay stored (and
readable) but are not applied while plans are disabled.

The account `plan` column is untouched. A community instance still stores `free` or `admin`, it just means nothing.
Turning plans on later applies the stored plans again.

## Front

`GET /system/info` feeds `usePlansEnabled()`. While it loads, or if it fails, plans count as off: no plan UI flashes on
a community instance, a hosted one shows it a beat later. When plans are off the front hides:

- the "Plan & usage" settings entry and page (`/settings/plan` redirects to the account page once the info is known),
- the plan label and "view details" link of the account page,
- the plan usage bar of the sidebar and the plan label of the workspaces (the personal one reads "Your own triggers"),
- the public event quota block of the trigger settings.

An API that predates this field (no `plans_enabled`) is read as a hosted one, which always had plans.

Not gated: the landing page pricing section and its nav link. They show before login, and `GET /system/info` needs an
authenticated account. A community deployment that serves the landing page needs an unauthenticated source for the
edition (a follow-up, not part of BEC-316).

## First account

On an empty instance the first account registered is the admin (plan `admin`), atomically. See
[Configuration](../configuration.md#first-account-bootstrap). There is no default account.

## Open question: paid accounts with plans disabled

Nothing stops an operator from starting a hosted database with `plans.enabled: false`: every paid account would run
without limits. A guard "refuse to start when accounts have a plan above `free` and plans are disabled" is not
implemented (undecided). It belongs in `runServe` right where `cfg.PlansEnabled()` is checked in `cmd/api/serve.go`,
as one count query on `accounts` before the services are wired.
