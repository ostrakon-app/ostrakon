# Changelog

All notable changes to Ostrakon are documented here.
This project adheres to [Semantic Versioning](https://semver.org).

## [0.13.0] - 2026-12-22

### Bug Fixes
- Drop queued public pane reads once their pane is gone (28af90d)
- Skip the seeded trigger in the public triggers warning (89f32b7)
- Bound public trigger events to the last 30 days (29698eb)
- Drop field_stats from the public metadata schema (c20efba)
- Create default panes only with the manage right (d7bf3ff)
- Say the public events list stops at 30 days (e26e14d)
- Hide trigger owner fields from public-only readers (60e709e)
- Bound public-only readers to the last 30 days of events (9e0fe45)
- Make trigger owner ids optional and guard the owner badge (d3b995f)
- Bound public-only facets and breakdown to the last 30 days (a6df7cd)
- Bound the public events list to the chart range (39f8551)
- Announce list states and pin the clock in tests (1c80552)
- Keep the hourly aggregate for recent mixed breakdowns (3048610)
- Keep the local day in date range inputs (42152aa)
- Say that a trigger slug is already taken (daabe75)

### Features
- Warn on public triggers left off and refuse public events (3966c6c)
- Let managers take down public panes of a trigger (e845244)

### Performance
- Keep the hourly aggregate for 30-day mixed breakdowns (0ab2337)

### Tests
- Expect no default panes for a tenant viewer (a81d78d)
- Raise the vitest test timeout to 30 s (9f9057a)

## [0.12.0] - 2026-12-21

### Features
- Add an instance switch for public triggers (573db4f)
- Hide public triggers when the instance disables them (cea67d0)
- Let a trigger manager make a pane public (3c53238)
- Show public panes on the public trigger page (8f9c437)

## [0.11.0] - 2026-12-15

### Bug Fixes
- Tighten oidc env allowlist and cookie check (9b2e567)
- Harden oidc session revocation and signup policy (d38372d)
- Redirect oidc flow errors by flow mode (25e96ba)
- Make account updates consistent and me resilient (7fb5d73)
- Keep session when callback cannot load the account (33931c2)
- Prompt step-up for sso-only account deletion (90ea9a1)
- Treat empty password hash as none in sql (12b1219)
- Return 403 on a wrong current password at /auth/password (118d592)
- Read a wrong current password as 403 on password change (fca9421)
- Answer 404 on OIDC flow routes when OIDC is off (989fec3)
- Bound tenant invitation expires_in to 1-720 hours (892ec33)
- Limit system info details to instance admins (afee963)
- Keep stale bundle detection for non-admin accounts (974ea9d)
- Reject access tokens of revoked sessions (e4c23e7)
- Deny access tokens of families without a session row (cf4ac5a)
- Return 401 on refresh token reuse (6ea7371)
- Keep revoke error and clear cookie on refresh 401 (d2e6910)
- Enforce validate tags in bindJSON (64fc962)
- Allow 720 hours on trigger invitations (5f71c1c)
- Stop register and OIDC signup from revealing taken emails (847967f)
- Surface username lookup errors on register conflict (ec6a280)
- Revoke sessions when set-credentials changes an account (4afeb93)
- Revoke on every set-credentials run and surface denylist errors (52abcc4)
- Redirect OIDC flows to hash routes of the SPA (34ff03b)
- Refuse a fragment or query on the OIDC redirect base URL (ea0cd19)
- Follow a later error param on the login page (d9e352a)
- Make the device decision and collection atomic (1a2e00a)
- Drop the pre-filled link from the device code response (84d8590)
- Paste the device code instead of pre-filling it (d8a10c8)
- Release the device grant even when the request is cancelled (788968e)
- Stop storing the browser's IP and user agent on CLI flows (d119768)
- Keep the OIDC error message when the page strips its query param (e60c710)
- Fix logout toast, password message, event labels, date locale (66f7d34)
- Flag logout after a password change, cache date formatters (522f11b)
- Ignore 401s from signed-out requests, fix password revoke text (219f73b)

### Build
- Add keycloak dev profile for oidc (9ef9445)
- Pin air and pnpm in dev images (f2da5db)

### Documentation
- Document oidc providers, linking and step-up (3115775)
- Describe the CLI SSO loopback login (c68d73c)

### Features
- Add oidc identity issuer and login event metadata (f6de72f)
- Add auth identity repository and username update (ac0816f)
- Load and validate oidc providers from env (56068c2)
- Carry the session id in access tokens (e3a8c22)
- Add oidc provider adapter with pkce and id token checks (f0fdebc)
- Store oidc flows and step-up marks in redis (99e733d)
- Add oidc login, signup, link and step-up service (c37aa28)
- Allow username rename and step-up confirmed account changes (fe310d0)
- Expose oidc login, link and step-up endpoints (4b994d9)
- Add oidc login, provider linking and username rename (6729e54)
- Reserve usernames that clash with routes or roles (fe5b569)
- Show a message for reserved usernames (e2d3695)
- Return to the Danger Zone after an OIDC step-up (755b816)
- Return to the Danger Zone after an OIDC step-up (6af1d8f)
- Add the device login grant for the CLI (47118a4)
- Add the CLI login confirm page (ae5a1b1)
- Add the ostra CLI SSO loopback login (a729e12)
- Add the CLI login confirmation page (6edaff0)

### Refactor
- Check reserved usernames only when creating or renaming (e85a87e)
- Tidy the OIDC return page comment, hook format and test assertion (5cf8f63)

## [0.10.0] - 2026-12-09

### Bug Fixes
- Align auth error codes and share password length helper (60e103d)

### Documentation
- Update auth, metrics and self-host guides for password auth (a27dfb5)

### Features
- Add password auth migration and account credential validation (d46219b)
- Replace blind-index lookup with username and email queries (4510114)
- Implement username/email/password auth service and drop OSP config (a2f47c3)
- Expose password auth endpoints, set-credentials and OpenAPI (9548c3c)
- Replace OSP screens with username/email/password auth (41285ae)

### Tests
- Use pre-047 account helper in historical migration tests (2f6a99d)

## [0.9.2] - 2026-12-01

### CI/CD
- Pin OSTRAKON_VERSION in the release commit (d33e68b)

## [0.9.1] - 2026-12-01

### CI/CD
- Check the redact_log snippet is the same in both Caddyfiles (07d4a08)

### Documentation
- Point self-host to published images and fix dead doc links (968489a)
- Make the selfhost walkthrough complete (4d44df7)
- Describe ACME email and health listener in selfhost Caddyfile (a2656cf)
- Drop the launch TODO from SECURITY.md (e7e61dd)
- Polish README presentation (e0eb1e4)
- Use symbol logo and OSP alert in READMEs (ba60990)

## [0.9.0] - 2026-11-26

### Bug Fixes
- Probe the image healthcheck on 127.0.0.1 (3d6bccb)
- Rename the default refresh cookie to os_refresh (b28538a)
- Tell a config error from a database that is not ready (a4a62c2)
- Count paid-plan tenants in the plans-disabled startup guard (77226f8)
- Keep a legacy Line pane as it is when its own chip is clicked (850824d)

### CI/CD
- Stop the release from redeploying the whole stack through Komodo (7629356)

### Chores
- Rename leftover BC_KEY snippet variable to OSTRAKON_API_KEY (954e084)
- Prepare the public repo after the split (5e0d01c)

### Features
- Group and search the explore key pickers (7953517)
- Add present and distinct per key to GET /events/schema (8093ef3)
- Colour code blocks from os tokens, fix API doc curl examples (5b649ca)
- Add per-key field_stats to GET /triggers/{id}/metadata (6b9c90a)
- Rebuild the Explore pane builder around a sentence and a preview (d941d37)

## [0.8.9] - 2026-11-25

### Bug Fixes
- Refuse the former dev stack JWT secret and generate one in make dev (c2ecee7)
- Drop the hosted instance defaults from ostra, swagger and web (61a7617)
- Declare the AGPL-3.0 license in the OpenAPI document (85ed7a8)
- Make chart badges and tiles AA, name picker colours in i18n (9a03131)

### Chores
- Neutralize personal hosts and IPs in public docs (5953bb6)

### Features
- Rename the remaining becounted identifiers (a8f0c7f)
- Add the trigger:create scope for keys that only create triggers (0a90fb5)
- Replace the logo and favicon with the Ostrakon shard (c76b2a5)
- Use the Figures rouges --os-* design tokens (615a043)
- Add a hidden ostra docs command for the Markdown reference (7356f24)
- Unify stored colours on the chart tokens and fix text contrast (ef10d7b)

### Refactor
- Move the user guides to the docs site (a26c03e)
- Drop the becounted fallbacks and rename the dev defaults (0e10455)
- Drop the landing and pricing pages, redirect / to the app (9c59711)

## [0.8.8] - 2026-11-25

### Bug Fixes
- Keep BECOUNTED_* env in the prod compose until cutover (9f405d4)
- Honor OSTRAKON_AUTH_JWT_SECRET and refuse placeholder secrets (9a7ebba)
- Resolve env vars to the real koanf keys (98e957c)
- Fall back to BECOUNTED_ when OSTRAKON_ is set but empty (0832125)
- Probe the API health on 127.0.0.1 in the self-host stack (5eccd1d)

### Build
- Generate the ostra API client from docs/openapi.json (d487104)
- Add the self-host compose stack (64b77e0)

### CI/CD
- Push ostrakon-* images next to the becounted-* ones (39d675d)

### Chores
- Drop the last Becounted names from messages and tests (b2f54c5)
- Fix the legacy prefix comment and cover mixed CLI config dirs (4e27c47)
- Mark required fields and uuid/date-time formats in the OpenAPI spec (ebda326)
- Type event metadata as raw JSON in the OpenAPI spec (36b8121)

### Documentation
- Rename Becounted to Ostrakon and document the transition fallbacks (65ffcdc)
- Document every env var and the prod impact of the mapping (9002927)
- Document editions, first account and automatic migrations (970d878)
- Document the plans guard, the WARN and the signup switch (34528e4)
- Add the self-host install guide (23e0847)
- Document retention, rate limits and the first account lock (c7241f2)

### Features
- Read OSTRAKON_* env vars, keep BECOUNTED_* as a fallback (3a944bf)
- Rename the bctl CLI to ostra, keep bctl as a deprecated alias (24736e6)
- Rename the app to Ostrakon (37bfe87)
- Warn on stderr when the API is older than ostra expects (e39cc77)
- Add edition, plans.enabled and database.auto_migrate keys (a6c5ad7)
- Report edition and plans_enabled in system info (aaad99e)
- Lift plan limits and quotas when plans are disabled (0b615ce)
- Make the first account of an empty instance the admin (325704e)
- Apply pending migrations when serve starts (2b90c40)
- Set edition saas in the prod and dev stacks (9ff1c2e)
- Hide plan UI when the instance has no plans (d70f38d)
- Refuse to start with paid accounts and plans disabled (8ab9ec6)
- Add signup.enabled to close registrations (9de5226)

### Refactor
- Rename the Go module to github.com/ostrakon-app/ostrakon/api (e56fabc)

### Tests
- Fail when the ostra CLI imports the API internals again (36616e1)

## [0.8.7] - 2026-11-23

### Bug Fixes
- Never offer the map with a sum measure (07573be)
- Refuse a map pane with a sum measure (3dfad5e)
- Bound sum results so they cannot overflow float8 (a672fc2)
- Bound the single-trigger and group stats queries (2a471ab)

### Documentation
- Show the positional name on bctl create (1bcb91c)
- Show the positional name in bctl create examples (ace9154)
- Document measure=sum:<key> on stats and breakdown (c19c435)
- Document the sum bound and fix the measure response note (18efe0f)

### Features
- Sum a numeric metadata key with measure=sum:<key> (0cdc1e9)
- Keep the measure in the pane config (118b048)
- Choose count or a sum of a numeric key in a pane (19974dd)

## [0.8.6] - 2026-11-23

### Bug Fixes
- Add message to auth middleware 400 and 401 errors (6980a88)

### Documentation
- Document bctl tenants and panes (0983543)

## [0.8.5] - 2026-11-20

### Bug Fixes
- Align api pool size with prod Postgres limit (8a35ef3)

### Features
- Cap default DB pool at 10, warn on oversize, set application_name (3f920de)

### Refactor
- Remove dead CleanupExpiredInvitations (4b8f8dc)

## [0.8.4] - 2026-11-20

### Bug Fixes
- Make retention interval configurable and stop it cleanly (c9879b8)
- Purge orphaned panes and test pane cleanup on scope delete (5359ac2)
- Stop bctl events stream on local token save errors (caa358a)
- Show full member id with copy and allow clearing org colour (f453649)
- Document that the tenant invitation preview needs a login (fe7cc95)
- Send logged-out invitees to login and back to the invitation (deb3c4e)

### Documentation
- Add manual account plan change runbook (52ec1e4)

### Features
- Add per-event SSE mode and bctl events stream --events (00f640f)
- Add an optional account display name (c298c78)

### Tests
- Stop migration 040/042 tests at 44 so 045 keeps their panes (2edacc0)

## [0.8.3] - 2026-11-20

### Bug Fixes
- Render fenced code without a language as a block (e853472)

### Documentation
- Add tenants and panes guides (EN/FR) (f5246f3)

### Features
- Add bctl events stream command (SSE) (da9f71f)

## [0.8.2] - 2026-11-19

### Bug Fixes
- Decide the release CI gate with jq on completed/success runs (b009d43)
- Silence SC2016 in the ci-green-gate test (980672f)
- Default cookie.secure to true (2d3699b)

## [0.8.1] - 2026-11-19

### Bug Fixes
- Redact credentials in Caddy and API logs (a51a37d)

## [0.8.0] - 2026-11-19

### Bug Fixes
- Ship the Caddyfile in the web image and pin Caddy (f7bf2e3)
- Silence shellcheck SC2034 in the web Caddy check (e1df057)
- JWT-only logout-all, real created_at on keys, SSE wire format (26d8358)
- English-only code blocks in the guides, route internal doc links (babd136)

### CI/CD
- Run the workflows on the self-hosted runners (d353eac)
- Always run integration tests, move the actions to Node 24 (ea5e1a8)

### Chores
- Fix the dev ports, generate the api help, state the Go version (503ad33)

### Documentation
- Align the in-app guides, api.md and auth.md with the API (208c073)
- Add a root README and fix the stale developer docs (1305688)
- Explain the unknown_field error in the troubleshooting guide (8ab1d0e)

### Features
- Bilingual in-app guides (en/fr) (d56cc96)
- Reject unknown fields in JSON request bodies (571310e)

## [0.7.1] - 2026-11-19

### Bug Fixes
- Generate docs/openapi.json from swag and show every endpoint (15c4cbb)
- Publish release images only after the tag and changelog are pushed (d5c424e)
- Silence shellcheck SC2016 in the release push test (180b99f)
- English swagger annotations, one swag invocation, /health root path (582414a)

### Features
- Serve the bctl downloads from the web image (d1e5513)
- Add bctl update to self-upgrade from the download site (b177030)

## [0.7.0] - 2026-11-19

### Bug Fixes
- Order breakdown pairs so aggregate and raw agree (c2bed01)
- Harden bctl hook mode and failure log (ae95650)
- Keep env and flag overrides out of bctl config set/unset (2eb2205)
- Report the real auth source and fix account usage (10013ee)

### Documentation
- Note the release gate limit right after a release (7dcfe56)
- Rewrite the bctl reference and add an in-app CLI guide (6150162)
- Fix the scope needed to send events (trigger:hit, not trigger:write) (5f3f818)
- Use trigger:hit in the API key example scopes (a1ac18b)

### Features
- Make bctl a drop-in sender for hooks and scripts (b262927)
- Publish bctl release binaries and a one-line installer (98a70b6)

### Refactor
- Rename Go module to github.com/hokanosekai/becounted/api (f66bbdb)
- Rename cmd/cli to cmd/bctl so go install yields bctl (9e7ddad)

## [0.6.2] - 2026-11-18

### Bug Fixes
- Recover flush panics and refuse pushes after shutdown (56c24ea)
- Reload once on stale chunks and surface modal render errors (f225190)
- Stop duplicate http metric series that break /metrics (2ba8803)
- Recover SSE broadcast panics and make the chunk-reload tests deterministic (18c1aa7)
- Drop id-labelled and dead Prometheus metrics (da7a6b2)

### Features
- Show the build version in Settings > About and in the sidebar (183c305)
- Add auth, business and dependency Prometheus metrics (3646766)
- Rebuild release images with the tag, add AGPL-3.0, refetch build info (d794c3a)
- Wire the SSE connection and message metrics (339b2ac)

### Tests
- Give the App tests explicit budgets and warm the app import (afb4095)

## [0.6.1] - 2026-11-18

### Bug Fixes
- Keep a failed create-trigger modal chunk from crashing the app (94fa514)

### Features
- Count lost ingest events and document delivery guarantee (2a172fe)

### Performance
- Lazy-load routes and split the react vendor chunk (6a16f05)

## [0.6.0] - 2026-11-18

### Bug Fixes
- Clear all eslint warnings and fail lint on new ones (96cf552)

### Documentation
- Document the per-tab SSE client ID contract (caed4d3)
- Fix OSP rotation wording on access token validity (51ec1c1)

### Refactor
- Remove the pane pinned state end to end (924d2cc)

### Tests
- Wait for SSE client unregistration after revoke (c251e3b)

## [0.5.1] - 2026-11-17

### Bug Fixes
- Make OSP rotation atomic (c1afeda)
- Scope trigger invitation deletion to the owned trigger (4403d06)

### Features
- Skip SSE echo only in the tab that emitted the event (094ae85)

## [0.5.0] - 2026-11-17

### Bug Fixes
- Pass the trigger name to the fire tooltips (41682d5)
- Make chart tooltips readable in dark theme and expose donut labels (62e1ecc)
- Stream the group page with the group's own owner filter (d5873df)
- Return slug_exists when a trigger slug is taken by another owner (006ce46)
- Keep pane list working when default panes cannot be computed (2948baa)
- Resolve client IP from X-Forwarded-For behind trusted proxies (4c082c4)
- Hide system metadata of foreign public triggers in GET /events (e3de955)
- Map trigger name unique violations to name_exists (fd0df93)
- Hide system metadata from public-only readers on per-trigger reads (15a01e1)
- Trim the OSP in the deletion use case like the login does (f395337)
- Sanitize SSE events for readers of a third party's public trigger (2dac908)
- Apply the public quota to authenticated hits on public triggers (3d32029)
- Clamp the client cursor into the scoped events window (ddcc4ab)
- Harden SSE fail-closed, public stats cap, grant revoke (ee40246)
- Keep trigger lists rendered when stats or enrichment fail (5562cdb)
- Stop the events export when the context is cancelled mid-stream (1554b01)
- Name the trigger in the dashboard fire tooltip (b0b423e)
- Truncate trigger timestamps to microseconds at construction (5848c36)
- Make public batch quota reservation work and serialise it (2466165)
- Use primary-fg text on primary backgrounds (730e530)
- End the session through one boundary and drop late responses (019942c)
- Send the upper bound of a custom range and keep past ranges static (996d7e2)

### Build
- Pin dev and test TimescaleDB to the prod image (80a060c)

### CI/CD
- Gate the API image push on unit and integration tests (545586e)

### Features
- Apply default Overview panes once per account and scope (44e5666)
- Live updates on the group page, hide badge without stream (8ea7855)
- Show a persistent banner on the login page after account deletion (78a38c1)
- Paginate events with a (time, id) cursor and list them across a scope (c6857cc)
- Tell a server outage from refused credentials on the auth page (c12400e)
- Add per-trigger stats for a scope of triggers (6fc4e6e)
- Add owner=all to GET /triggers and GET /groups (93e949b)
- Load list sparklines with one scoped stats request (0868661)
- Add scoped metadata schema and facets endpoints (5369392)
- Add the All workspaces selector and a workspace field on create (1e60b08)
- Serve the events explorer and group panes from scoped endpoints (8e5312b)
- Follow the active workspace on the events page (e80325f)
- Return the caller's role in each GET /tenants element (6c5c65b)
- Add `audit orphans` command for tenant-less triggers and groups (7fdc35f)
- Refuse stale trigger updates with optimistic locking (708b5cf)
- Compute pane figures server-side with GET /events/breakdown (0880500)
- Flag partial pane figures when the scope is truncated (3b2e639)
- Serve hour and weekday breakdowns from an hourly aggregate (c7196cb)
- Drive the Overview from one page range with per-pane override (dd11615)
- Reorder Overview panes by drag and drop and pick half or full width (8e34713)
- Edit an Overview pane directly in a single-chart Explore (fcb736b)
- Delete panes from the UI and re-pin the unpinned ones (33461cc)

### Tests
- Wait longer for the cold GeoMap canvas render (1ac4a8e)

## [0.4.0] - 2026-11-16

### Bug Fixes
- Reject empty trailing target in tenant:member scopes (81bae8f)
- Sync bc-* design tokens to BeCounted palette (643952b)
- Enforce tenant role hierarchy and scope invitation revocation (0973d6f)
- Strip system metadata from public events (1358131)
- Subscribe SSE to the account's accessible triggers only (e0760f4)
- Close attribution oracles on public event endpoints (9101de0)
- Revoke deleted-account credentials + SSE robustness (d8638c8)
- Pin triggers.account_id to the trigger owner (e599d5a)
- Backfill sessions.family_id for legacy sessions (a3a74f1)
- Harden trigger ownership check migration (d0fc4d7)
- Make session family backfill deterministic (baa58bf)
- Harden SSE stream control across instances (d0db158)
- Use defined tokens and drop duplicated page containers (79a2aec)
- Open organizations from the workspace switcher (467f79a)
- Add error boundaries so a render throw keeps the shell (b3d8ad6)
- Feed the dashboard stream from SSE batch events (208d686)
- Expire auth state without user action (d59ab65)
- Drop removed isAuthenticated from SSE test (540a4d1)
- Split SSE batch broadcast by source (584782f)
- Make lint pass and add web CI quality gate (a95f9cd)
- Require tenant read scope on owner-filtered lists (511fe76)
- Widen events time column to stop dot overlap (e13ab8c)
- Update public trigger counter via SSE batch (a34e56f)
- Keep events explorer unscoped and harden 403 fallback (dcbada9)
- Point live stream explorer link to /events (3de3734)
- Commit custom range only on apply (2fdab56)
- Refresh expired session on public pages (bf31c04)
- Keep scoped SSE streams out of account-level pushes (d92d612)
- Pin docs sidebar below the header on scroll (fade30f)
- Account for footer in docs sidebar height cap (6c8fad8)
- Solder SSE follow-ups after scoped-stream reviews (7cd3c47)
- Keep select clear option and close footer popover (f77eef0)
- Honour IsUnlimited in Tenant.CanCreateTrigger (a0cbaec)
- Keep optimistic public-event increment on settle (506318d)
- Unify session refresh and add a timeout (98d5fd7)
- Avoid redundant refresh on stale 401 and dedupe logout (167ff89)
- Revoke tenant events from unscoped SSE streams (26a1ce9)
- Align dashboard header controls on one axis (d8b1adb)
- Reconnect SSE after a server-side close and toast once (a196737)
- Drop transferred triggers from streams that lost access (871e69a)
- Run trigger revocation off the dispatch loop with a bounded check (afa88ae)
- Grant access token on concurrent refresh within a grace window (995e09e)
- Make refresh rotation atomic and harden the grace path (d856d93)
- Delete organizations atomically and close every member's streams (bca1d58)
- Require manage access to update or delete a trigger (4fcf3dd)
- Return 409 on trigger name conflict when deleting an org (5339de9)
- Keep sessions and login history visible on partial errors (6d9cb5c)
- Make group triggers owner-aware so org groups show tenant data (0f73dae)
- Bound the CSV export and report mid-stream failures (14ae875)
- Cut stuck CSV exports and label the client-side export (2c6b76b)
- Make GET/PATCH/DELETE /groups/:id owner-aware (d593bdd)
- Refuse to purge an account whose tenant gained a member (e828c35)
- Close 3 authz gaps from the BEC-187 review (7e3666b)
- Require tenant manager and tenant:write for org triggers (85a2c64)
- Address round 1 review of server-side facets (eb910ee)
- Close getGeo in the event repository after the rebase (819a435)
- Stop DeleteExpired deleting live events across chunks (8636a75)

### CI/CD
- Run integration tests in CI (cde8bd8)
- Harden CI gates against false green (29c2ff6)

### Chores
- Session team config and ship-ticket on the team protocol (69091ef)
- Clean up after the BEC-87 audit (187e5f3)

### Documentation
- Regenerate swagger for public trigger and tenant fields (677ce69)

### Features
- Rework app shell and navigation to design v4 (dd0dabb)
- Add shared UI component library primitives (2019a36)
- Rework settings to design v4 (c9ba2ea)
- Rework dashboard to design v4 (c837898)
- Build organizations section and rework invitation page (08a83ae)
- Rework triggers to design v4 (82dc978)
- Rework public trigger and docs pages to design v4 (78f475a)
- Build global events explorer page (c9b4fff)
- Rework groups to design v4 (11538e9)
- Expose trigger owner and visibility in responses (bad1fdc)
- Show trigger owner and visibility badges (88c597e)
- Add Explore pane persistence (72b019c)
- Wire Explore panes to the panes API and dashboard (145ca69)
- Add sessions, login history and GeoIP enrichment (1729e00)
- Delete account with cascade and OSP confirmation (50ac0e1)
- Bundle repo docs markdown into the in-app docs (7349ec6)
- Align plan page on the API plan tiers (ca4b431)
- Expose tags and owner on public trigger payloads (65673b7)
- Expose and persist tenant color and trigger count (1d99904)
- Align global primitives on the design scale (1bf5a7c)
- Align shell, dashboard, events, settings and docs on the design (8d833ce)
- Rebuild the explore page on the design (6a088cc)
- Complete the trigger detail on the design (bb7cb14)
- Align organizations on the design (b2adcf4)
- Align trigger settings and the create modal on the design (4a020df)
- Give the group detail its four tabs (5a38de0)
- Use the design logo mark (a9f4de2)
- Share one workspace selection between shell and org pages (e764b50)
- Add owner filter to trigger and group lists (264aa98)
- Add Select and SegmentedControl primitives (14e69dc)
- Align wall trigger cards with KPI cards (fd52539)
- Scope trigger and group lists to active workspace (95e6a71)
- Add ChartControls and useChartControls hook (83e5757)
- Add dev migrate targets and migration lag warning (bac3139)
- Respect max_batch_size when firing events (c6a37a7)
- Scope authenticated SSE stream to active workspace (7b1296f)
- Create resources in the active workspace (f1a6be3)
- Apply tenant plan quota to trigger creation (18db62c)
- Migrate graph pages to ChartControls (4477621)
- Migrate native selects to the shared Select component (589c622)
- Add GET /groups/:id/geo (725c0e2)
- Show active sessions and login history in security settings (5d5a188)
- Paginate the group events tab by cursor (7cf2a82)
- Export trigger events as streamed CSV (5002661)
- Make trigger visibility an explicit private|public field (e5014c3)
- Render geo map from the dashboard geo endpoints (0bfbc8a)
- Delete accounts asynchronously and return 202 (fcd67c7)
- Delete account from settings with OSP confirmation (7917866)
- Compute explorer facets server-side (1f8102b)
- Add dev-only seed geo command for GeoMap preview (342b5e4)
- Make the map a first-class Explore pane visualization (340c336)

### Refactor
- Single source of truth for scope action validation (485ee5b)
- Drop dead code and fix timestamp comparison (0e94ca8)

### Tests
- Add testcontainers integration test harness (2a57fb2)
- Cover the workspace switcher organizations entry (88abcb8)
- Add postgres scoping and cascade integration tests (e65de2b)
- Cover geoip MaxMind lookup with official fixture (4d84976)
- Cover close-tenant revocation across instances (d13cc3e)
- Fix data race in the refresh token mock and run CI with -race (7483cff)
- Use the private visibility in the straggler trigger fixture (01a25b6)
- Roll back to migration 031 in the visibility migration test (5970b0d)
- Return copies from the invitation mocks (2cf424f)
- Add getGeo to the facets use case repository stub (8f88e0b)

## [0.3.0] - 2026-11-15

### Bug Fixes
- Make CLI CSV output deliberate (2092a78)
- Require JWT for trigger transfer route (e57373b)
- Restrict trigger transfer to admin/owner and validate target (60e60a6)
- Normalize legacy trigger fields on single-trigger transfer (e3fd4bb)
- Wire group_id through trigger creation (093bb27)
- Name required scope in 403 messages (8729e4b)

### Chores
- Conform Claude Code config to Anthropic recommendations (8c4a931)

### Documentation
- Register only displays the OSP, never stores it (ab897ce)
- Regen swagger (sync /groups + annotation drift) (3aa67ee)

### Features
- Add bctl CLI (3d1be28)
- Auto-refresh bctl access token (d5475a7)
- Guard JWT-only CLI commands against API key auth (755e75f)
- Use HMAC-SHA256 blind index for OSP lookup (659faba)
- Expose group:* scopes in API key UI (8c8d40e)

### Tests
- Expect 204 No Content on delete handlers (bfc6b68)

## [0.2.0] - 2026-11-14

### Bug Fixes
- Correct auth flow, scope format, and API field names in guides (70f6fac)
- Make DB/Redis internal-only, bind API to 3001 (dcd3282)
- UUID type cast in quota advisory lock queries (13b02e2)
- Invitation i18n keys + group trigger counter (afe5277)
- Update group caches on trigger event optimistic updates (42424ed)
- Invalidate group caches after trigger events (36b262f)
- Swagger coverage, error handling, consistency fixes (551e3de)
- Update errors.md — sentinels live in service/ not domain/ (d5ebcca)
- Build web image from repo root context (59ecd7d)

### CI/CD
- Replace per-submodule CI with monorepo CI (7c8458f)

### Chores
- Add design doc, remove stale tool artifacts (0ee94ba)
- Fix broken symlinks, add AI conventions plan (bb07e0c)
- Gitignore .claude/workflows/ (800445c)

### Documentation
- Add groups + troubleshooting guides, regenerate swagger, fix index (ca426da)
- Add all undocumented API routes to api.md (674315f)
- Fix env vars, SSE guide, groups guide accuracy (ad4773d)

### Features
- Add AI agent conventions — 11 rules, 6 skills, 1 hook (9d6e130)
- UX fixes — 1 (21270cf)
- UX fixes — 2 (bf30493)
- UX fixes — 3 (73df0be)
- UX fixes — 4 (6afd699)

### Refactor
- Consolidate docs, remove serena (b696c82)
- Remove git submodules, absorb api + web into monorepo (93540d8)
- Move docker-compose and Caddyfile into docker/ (1477dd8)
- Remove local Docker registry, all images via CI (300b2c4)
- Simplify Makefiles (aeb262f)

## [0.1.1] - 2026-05-28

### Chores
- Bump to c83afd4 — Umami analytics tracking (79c87a1)

## [0.1.0] - 2026-05-27

### Bug Fixes
- Bump api to 37bd8c1 (migration 022 CONCURRENTLY fix) (111eed0)

## [0.0.1] - 2026-05-27

### CI/CD
- Gated release + rollback workflows (no PAT) + changelog (c90c2c2)

### Chores
- Update subproject commits for api and web modules (a8232ec)
- Update api submodule pointer to fb2d037 (6e09391)
- Update web submodule pointer and add CLAUDE.md (eb3ae68)
- Update web submodule pointer (plan-a task-1) (ec69b94)
- Update web submodule pointer (plan-a docs) (12ec2e5)
- Update web submodule pointer (plans B+C) (5fcd985)
- Add agents config, claude settings and skills-lock (aa3b162)
- Update web submodule pointer (plan-a foundation complete) (092d416)
- Update web submodule pointer (fix shadcn token collision) (667a70e)
- Update web submodule pointer (plan-b components + layout shells) (2479bbb)
- Update web submodule pointer (plan-b review fixes) (6e5d5a0)
- Update web submodule pointer (plan-c sections + pages complete) (499c88e)
- Update web submodule pointer (plan-c review fixes) (47a65fd)
- Add dogfood QA report + update skills-lock (5c566c3)
- Update web submodule pointer (post-dogfood fixes: ISSUE-001,002,003,004) (427ab4f)
- Update web submodule pointer (ISSUE-005 i18n + icon migration) (128c319)
- Update web submodule pointer (ISSUE-005 + nav dedup DocsPage) (9db7e5b)
- Update web submodule pointer (SSE events list fix + docs navbar fix) (c938a09)
- Update web submodule pointer (dogfood fixes: sticky header, live bubble, chart refresh) (d1e36d9)
- Update web submodule pointer (explore header + SSE chart real-time) (ecabd73)
- Update web submodule pointer (explore spacing fix) (9e8d7bf)
- Update web submodule pointer (public trigger details redesign) (da1983a)
- Add dogfood + frontend skills and session outputs (bc213ad)
- Update web submodule pointer (landing header fix) (6c0b612)
- Update web submodule pointer (landing demo + real stats) (22b94a8)
- Update web submodule pointer (pricing anim + clicker feed fixes) (1f2bd98)
- Update web submodule pointer (pricing anim double-play fix) (bd43073)
- Update web submodule pointer (pricing card transition-all fix) (63a5745)
- Update web submodule pointer (EventsLog redesign) (ec921b5)
- Update web submodule pointer (EventsLog redesign + section reorder) (24c81ea)
- Update web submodule pointer (trigger settings sidebar layout) (7f8797e)
- Add brainstorm artefacts for EventsLog UX redesign (b4d1efc)
- Update web submodule pointer (trigger details header fix) (755391c)
- Update web submodule pointer (trigger ID card) (6df77ea)
- Update web submodule pointer (trigger ID card sizing) (6eb7485)
- Update web submodule pointer (trigger settings style alignment) (29a12bd)
- Update web submodule pointer (integration guide real URL) (45e3479)
- Update web submodule pointer (TS errors clean) (f11b6b1)
- Update web submodule pointer (tech debt cleanup) (b6ad907)
- Update web submodule pointer (playground URL fix) (0d8bd73)
- Update web submodule pointer (i18n coverage for trigger pages) (17fdfe6)
- Update web submodule pointer (ESLint + Prettier + Vitest + test suite) (e269e8b)
- Update api submodule pointer (trigger groups full implementation) (e968d54)
- Update web submodule pointer (CreateGroupModal + inline create) (a3c8a57)
- Update submodule pointers (group fixes) (013a9e3)
- Update api submodule pointer (bctl CLI v1) (20c49e1)
- Update api submodule pointer (gitignore bin/) (3f24e5e)
- Update api submodule pointer (gitignore cli binary) (51bfbe7)
- Gitignore dogfood-output/ (0639a63)
- Update web submodule pointer (dashboard unified grid + i18n) (54720e8)
- Update web submodule pointer (trigger limit greying + i18n fix) (ac2215c)
- Update web submodule pointer (i18n fixes + danger zone dedup) (aee3850)
- Update api submodule pointer (fail-safe rate limiter for auth) (5c67ede)
- Update web submodule pointer (modal close button hover fix) (2c0c0bb)
- Update web submodule pointer (modal close button click target fix) (82a0934)
- Update web + api submodule pointers (276 new tests) (cbbfa0d)
- Update web submodule pointer (API client tests BEC-33) (bba1a34)
- Add .codex to gitignore (0996756)
- Update api submodule pointer (quota bypass fix BEC-37) (715cb99)
- Update api submodule pointer (auth middleware logging BEC-38) (ac97c5b)
- Update api submodule pointer (timing attack fix BEC-39) (de36d4e)
- Update api submodule pointer (tenant authz centralization BEC-40) (6076c51)
- Update api submodule pointer (visibility + color fix BEC-41, BEC-48) (3606d56)
- Update api submodule pointer (proxy IP + rate limiter + registration + retention BEC-42/43/44/45) (d6299df)
- Update api submodule pointer (SSE token log stripping BEC-46) (de02c1c)
- Update submodule pointers (BEC-47/51/52/53 metadata, SSE refactor, scope parsing, schema perf) (f01675b)
- Update submodule pointers (Docker hardening, TS strictness, DB indices) (c693d6b)
- Update web submodule pointer (type alignment + i18n fix BEC-50/55) (79cca22)
- Update submodule pointers + cookie config (BEC-58) (4f1aa0d)
- Update api submodule pointer (cookie validation fixes BEC-58) (42101aa)
- Update api submodule pointer (HttpOnly cookie auth handlers) (365c0c2)
- Update web submodule pointer (cookie-based auth migration) (c1e27fc)
- Update web submodule pointer (SSE cookie credentials) (2431b63)
- Add node_modules/ to .gitignore (9087aca)
- Pin api/web submodules to CI-built main for first release (8f29ccb)

### Features
- Initialize project structure and configuration for Becounted (0d19be1)
- Add Docker registry configuration and update image references in Makefile and docker-compose (cf5a3ad)
- Add configuration for TypeScript and AI service images, update Caddyfile for CloudFlare support (e880ee8)
- Trigger groups — full implementation (API + Web) (2e96e6d)


