# Editions: community and saas (BEC-316)

One binary and one web bundle serve the `saas` and community editions. Only the configuration tells them
apart. The community edition has no crippled feature: it runs the same code, with the plan limits and quotas switched
off.

## Configuration

| Key | Values | Default |
|-----|--------|---------|
| `edition` | `community`, `saas` | `community` |
| `plans.enabled` | `true`, `false`, unset | unset |
| `public_triggers.enabled` | `true`, `false`, unset | unset |

`plans.enabled` unset follows the edition (`community`: off, `saas`: on). An explicit value always wins. Details,
env vars and prod notes: [Configuration](../configuration.md#edition-and-plans-bec-316). The effective values are
returned by `GET /api/v1/system/info` as `edition` and `plans_enabled`.

`public_triggers.enabled` follows the edition the same way (`community`: off, `saas`: on) and is independent of
`plans.enabled`. See [Public triggers](#public-triggers).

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

Retention is decided when an event is stored and never recomputed. Events stored before a switch keep their
`expires_at`: with plans disabled afterwards, events stored with a 7 day expiry are still purged on schedule, and
events stored at `9999-12-31` are never purged, even if the instance later becomes a `saas` one.

Not plan limits, so unchanged: the per-IP limiter of the public routes (abuse protection), the export and scoped
listing concurrency limits, the stats timeout, the buffer. Quotas set by an owner on a trigger stay stored (and
readable) but are not applied while plans are disabled.

The account `plan` column is untouched. A community instance still stores `free` or `admin`, it just means nothing.
Turning plans on later applies the stored plans again.

## Public triggers

A community instance is private by default: nobody gets an anonymous view of a trigger unless the admin turns
`public_triggers.enabled` on. With it off, `visibility=public` is refused (`403 public_triggers_disabled`), every
`/public/*` route answers `404`, and triggers already public in the database stay as they are but read as private for
everyone except their owner, organization members and grantees. Nothing is migrated, so switching back on restores
them. Details: [Configuration](../configuration.md#public-triggers).

Turning `allow_public_events` on is refused with the same `403 public_triggers_disabled` while the switch is off:
`true` on create, and a change from off to on on update. A trigger that already has it on stays editable, and
`allow_public_events=false` always passes.

**Upgrade note.** A community instance that already has public triggers must set
`OSTRAKON_PUBLIC_TRIGGERS_ENABLED=true` to keep serving them. Otherwise they read as private (`404` on `/public/*`).
No data is removed, and turning the switch back on restores them. At startup the API logs a warning with the count
when the switch is off and public triggers exist, the seeded Global Clicker excluded.

**Seeded trigger.** A database always contains the Global Clicker trigger seeded by migration `019` (system owner,
public, open to anonymous events). With the switch off it can be neither read nor fed.

`GET /api/v1/system/features` (no auth, per-IP rate limited) returns `{"edition", "public_triggers", "signup"}` so a
client can adapt before login.

## Front

`GET /system/info` feeds `usePlansEnabled()`. While it loads, or if it fails, plans count as off: no plan UI flashes on
a community instance, a hosted one shows it a beat later. When plans are off the front hides:

- the "Plan & usage" settings entry and page (`/settings/plan` redirects to the account page once the info is known),
- the plan label and "view details" link of the account page,
- the plan usage bar of the sidebar and the plan label of the workspaces (the personal one reads "Your own triggers"),
- the public event quota block of the trigger settings.

An API that predates this field (no `plans_enabled`) is read as a hosted one, which always had plans.

## First account

On an empty instance the first account registered is the admin (plan `admin`), atomically. See
[Configuration](../configuration.md#first-account-bootstrap). There is no default account.

The first-account risk window: an instance exposed before its first account exists can be claimed by whoever
registers first. Self-hosters create the first account before exposing the instance, then close registrations with
`signup.enabled: false` (default `true`, `POST /auth/register` then answers `403 registration_disabled`).

Closing registrations before the first account exists locks the instance: nobody can register, and a closed instance
cannot bootstrap. Procedure for a safe first start: leave `signup.enabled` at `true`, register the admin account
(before the instance is reachable by anyone else), set `OSTRAKON_SIGNUP_ENABLED=false`, restart. To recover from a
locked instance, set it back to `true` and restart.

The bootstrap is not specific to the community edition: `CreateBootstrap` runs in `saas` too. A hosted database that
was emptied (every account deleted) gives `plan=admin` to the next registrant. Keep registrations closed, or the
database backed up and never reset, on a hosted instance.

An instance that runs without plans has no per-account rate limit at all (read, write, ingestion). Only the per-IP
limiter of the public routes remains. Put a reverse proxy with its own rate limit in front of an exposed instance, see
[Configuration](../configuration.md#rate-limits-without-plans).

## Startup warning and guard

- Whenever plans end up disabled, startup logs a WARN line saying no plan limits and no quotas are applied.
- Guard (`service.CheckPlansConfig`, called from `runServe` after the migrations): with plans disabled the API refuses
  to start when an account or an organization (tenant) is on a paid plan (`premium`, `enterprise`, from
  `domain.PaidPlans()`). A tenant counts whatever its owner's plan is. `free`, `admin` and the reserved system account
  do not count. A failing check also stops the startup (fail closed). No bypass: the fix
  is `edition: saas` or `plans.enabled: true`. This protects a hosted database from a config that lost its edition.
- Release prerequisite: infra sets `edition: saas` and `plans.enabled: true` in the mounted prod config (or the env
  forms, `OSTRAKON_`) before the deployment. An omission makes the container restart-loop on the
  guard instead of silently dropping the limits.
