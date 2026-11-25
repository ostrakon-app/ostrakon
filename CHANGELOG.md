# Changelog

All notable changes to Ostrakon are documented here.
This project adheres to [Semantic Versioning](https://semver.org).

## [0.8.9] - 2026-11-25

### Bug Fixes
- Keep ostra events send --hook silent with legacy BCTL_ variables (c3e73a7)
- Refuse the former dev stack JWT secret and generate one in make dev (8b1144a)
- Drop the hosted instance defaults from ostra, swagger and web (8dfb547)
- Declare the AGPL-3.0 license in the OpenAPI document (510f83e)
- Make chart badges and tiles AA, name picker colours in i18n (d303ed2)

### Chores
- Neutralize personal hosts and IPs in public docs (cf1a4de)

### Documentation
- Drop the per-repo codes of conduct in favour of the org default (912bf49)

### Features
- Rename the remaining becounted identifiers (1897bde)
- Add the trigger:create scope for keys that only create triggers (e90de8a)
- Replace the logo and favicon with the Ostrakon shard (b2f87ba)
- Use the Figures rouges --os-* design tokens (ebdfe23)
- Add a hidden ostra docs command for the Markdown reference (786f7de)
- Unify stored colours on the chart tokens and fix text contrast (915287f)

### Refactor
- Move the user guides to the docs site (64b84e3)
- Drop the becounted fallbacks and rename the dev defaults (383def9)
- Drop the landing and pricing pages, redirect / to the app (4699184)

## [0.8.8] - 2026-11-25

### Bug Fixes
- Keep BECOUNTED_* env in the prod compose until cutover (0973729)
- Honor OSTRAKON_AUTH_JWT_SECRET and refuse placeholder secrets (1e4927d)
- Satisfy shellcheck in the ostra smoke test (20db2f3)
- Resolve env vars to the real koanf keys (81efba0)
- Fall back to BECOUNTED_ when OSTRAKON_ is set but empty (9eca379)
- Probe the API health on 127.0.0.1 in the self-host stack (8fa5f31)

### Build
- Generate the ostra API client from docs/openapi.json (4d51cfd)
- Map OpenAPI integers and numbers to int64 and float64 (e3b2008)
- Add the self-host compose stack (b3dd462)

### CI/CD
- Push ostrakon-* images next to the becounted-* ones (c289145)

### Chores
- Rename Becounted to Ostrakon in the AI conventions (ec79e45)
- Drop the last Becounted names from messages and tests (9b5ef38)
- Fix the legacy prefix comment and cover mixed CLI config dirs (4ed1548)
- Mark required fields and uuid/date-time formats in the OpenAPI spec (586248c)
- Type event metadata as raw JSON in the OpenAPI spec (a0912e1)

### Documentation
- Rename Becounted to Ostrakon and document the transition fallbacks (3454f22)
- Document the generated ostra client and add the MIT licence (3815af7)
- Document every env var and the prod impact of the mapping (80845a2)
- Add community files for the ostrakon repo (7a32805)
- Add community files for the ostra repo (5037431)
- Add plugin skeleton and org profile files (824d0b0)
- Document editions, first account and automatic migrations (219de29)
- Document the plans guard, the WARN and the signup switch (c22b685)
- Add the self-host install guide (05c2f70)
- Document retention, rate limits and the first account lock (1f96e11)
- Replace the self-host and edition TODO markers in the READMEs (2837c2b)
- Use the official Contributor Covenant 2.1 text in oss/ (0a5a31c)
- Apply the BEC-332 audit fixes to the oss/ files (796e352)
- List every field the plugin sends and fix the review findings (fa029f4)

### Features
- Read OSTRAKON_* env vars, keep BECOUNTED_* as a fallback (2bc496a)
- Rename the bctl CLI to ostra, keep bctl as a deprecated alias (350a836)
- Rename the app to Ostrakon (f3840f0)
- Warn on stderr when the API is older than ostra expects (b0e1303)
- Add edition, plans.enabled and database.auto_migrate keys (3790154)
- Report edition and plans_enabled in system info (ffc0a42)
- Lift plan limits and quotas when plans are disabled (eaff180)
- Make the first account of an empty instance the admin (fe7d8b7)
- Apply pending migrations when serve starts (a23f94a)
- Set edition saas in the prod and dev stacks (7a5b45d)
- Hide plan UI when the instance has no plans (5465e88)
- Refuse to start with paid accounts and plans disabled (89d68e1)
- Add signup.enabled to close registrations (175ab55)

### Refactor
- Rename the Go module to github.com/ostrakon-app/ostrakon/api (9862e37)
- Move the ostra CLI to the generated API client (f9c33a4)

### Tests
- Fail when the ostra CLI imports the API internals again (afbf237)
- Add a smoke test of ostra against a real local API (fc84b7a)

## [0.8.7] - 2026-11-23

### Bug Fixes
- Never offer the map with a sum measure (a7db9b2)
- Refuse a map pane with a sum measure (4015f0e)
- Bound sum results so they cannot overflow float8 (6143d1e)
- Bound the single-trigger and group stats queries (f8ecdaf)

### Documentation
- Show the positional name on bctl create (4a6afcf)
- Show the positional name in bctl create examples (ddc6399)
- Document measure=sum:<key> on stats and breakdown (3334c6f)
- Document the sum bound and fix the measure response note (fc32e49)

### Features
- Accept the name as a positional arg on bctl create (7c3ed13)
- Sum a numeric metadata key with measure=sum:<key> (b6f684c)
- Add --measure to bctl events stats (b826fdc)
- Keep the measure in the pane config (4be8fa2)
- Choose count or a sum of a numeric key in a pane (2568b0c)

## [0.8.6] - 2026-11-23

### Bug Fixes
- Accept uppercase pane ids and hide empty tenant description (636c11f)
- Add message to auth middleware 400 and 401 errors (3212556)

### Documentation
- Document bctl tenants and panes (cff202f)
- Note tenants delete uses --yes while others use --force (9ba5f66)

### Features
- Add bctl tenants commands (fa62f00)
- Add bctl panes commands (164c5c5)

## [0.8.5] - 2026-11-20

### Bug Fixes
- Align api pool size with prod Postgres limit (7680735)

### Features
- Cap default DB pool at 10, warn on oversize, set application_name (8be900c)

### Refactor
- Remove dead CleanupExpiredInvitations (154d76c)

## [0.8.4] - 2026-11-20

### Bug Fixes
- Make retention interval configurable and stop it cleanly (7805c16)
- Purge orphaned panes and test pane cleanup on scope delete (6ca5f36)
- Stop bctl events stream on local token save errors (f325060)
- Show full member id with copy and allow clearing org colour (a2044f8)
- Document that the tenant invitation preview needs a login (71060b8)
- Send logged-out invitees to login and back to the invitation (a8a5bd1)

### Documentation
- Add manual account plan change runbook (4926fba)

### Features
- Add per-event SSE mode and bctl events stream --events (4943946)
- Add an optional account display name (dcaccb5)

### Tests
- Stop migration 040/042 tests at 44 so 045 keeps their panes (9207825)

## [0.8.3] - 2026-11-20

### Bug Fixes
- Render fenced code without a language as a block (1be05e2)

### Documentation
- Add tenants and panes guides (EN/FR) (9655a9b)

### Features
- Add bctl events stream command (SSE) (4adddfc)

## [0.8.2] - 2026-11-19

### Bug Fixes
- Decide the release CI gate with jq on completed/success runs (9bb69f2)
- Silence SC2016 in the ci-green-gate test (44dd3a3)
- Default cookie.secure to true (90ce319)

## [0.8.1] - 2026-11-19

### Bug Fixes
- Redact credentials in Caddy and API logs (0444095)

## [0.8.0] - 2026-11-19

### Bug Fixes
- Ship the Caddyfile in the web image and pin Caddy (6192094)
- Silence shellcheck SC2034 in the web Caddy check (5b0b40a)
- JWT-only logout-all, real created_at on keys, SSE wire format (6427108)
- English-only code blocks in the guides, route internal doc links (7cf301f)

### CI/CD
- Run the workflows on the self-hosted runners (674ae28)
- Always run integration tests, move the actions to Node 24 (0134786)

### Chores
- Fix the dev ports, generate the api help, state the Go version (3718ced)

### Documentation
- Align the in-app guides, api.md and auth.md with the API (6f0f6a1)
- Add a root README and fix the stale developer docs (619aa4d)
- Explain the unknown_field error in the troubleshooting guide (6f5e868)

### Features
- Bilingual in-app guides (en/fr) (7e9ceac)
- Reject unknown fields in JSON request bodies (cca1f1d)

## [0.7.1] - 2026-11-19

### Bug Fixes
- Generate docs/openapi.json from swag and show every endpoint (574509d)
- Publish release images only after the tag and changelog are pushed (57e9cdb)
- Silence shellcheck SC2016 in the release push test (ac75007)
- English swagger annotations, one swag invocation, /health root path (e7150b9)

### Features
- Serve the bctl downloads from the web image (bd8530c)
- Add bctl update to self-upgrade from the download site (c5ec0ad)

## [0.7.0] - 2026-11-19

### Bug Fixes
- Order breakdown pairs so aggregate and raw agree (8fd01dd)
- Harden bctl hook mode and failure log (0a17e30)
- Keep env and flag overrides out of bctl config set/unset (5210caa)
- Treat any 2xx as success in bctl events send (9e810eb)
- Report the real auth source and fix account usage (fced397)
- Reject an empty icon in bctl groups update before any request (fde87f1)

### Documentation
- Note the release gate limit right after a release (0790f75)
- Rewrite the bctl reference and add an in-app CLI guide (e3df3fe)
- Fix the scope needed to send events (trigger:hit, not trigger:write) (00f1558)
- Use trigger:hit in the API key example scopes (964129a)

### Features
- Make bctl a drop-in sender for hooks and scripts (674bf88)
- Publish bctl release binaries and a one-line installer (eaeee80)

### Refactor
- Rename Go module to github.com/hokanosekai/becounted/api (215fda3)
- Rename cmd/cli to cmd/bctl so go install yields bctl (a2917ac)

## [0.6.2] - 2026-11-18

### Bug Fixes
- Recover flush panics and refuse pushes after shutdown (4950891)
- Reload once on stale chunks and surface modal render errors (bcd0d51)
- Stop duplicate http metric series that break /metrics (14e2666)
- Recover SSE broadcast panics and make the chunk-reload tests deterministic (1c63719)
- Drop id-labelled and dead Prometheus metrics (0a649f1)

### Features
- Show the build version in Settings > About and in the sidebar (fee61dc)
- Add auth, business and dependency Prometheus metrics (289ea92)
- Rebuild release images with the tag, add AGPL-3.0, refetch build info (0eddcb3)
- Wire the SSE connection and message metrics (c063064)

### Tests
- Give the App tests explicit budgets and warm the app import (e4fa49d)

## [0.6.1] - 2026-11-18

### Bug Fixes
- Keep a failed create-trigger modal chunk from crashing the app (b657b7c)

### Features
- Count lost ingest events and document delivery guarantee (e6e90dc)

### Performance
- Lazy-load routes and split the react vendor chunk (89f6aba)

## [0.6.0] - 2026-11-18

### Bug Fixes
- Clear all eslint warnings and fail lint on new ones (683a779)

### Documentation
- Document the per-tab SSE client ID contract (f4ee4a7)
- Fix OSP rotation wording on access token validity (3170a78)

### Refactor
- Remove the pane pinned state end to end (1a521e3)

### Tests
- Wait for SSE client unregistration after revoke (462d728)

## [0.5.1] - 2026-11-17

### Bug Fixes
- Make OSP rotation atomic (8983084)
- Scope trigger invitation deletion to the owned trigger (2530325)

### Features
- Skip SSE echo only in the tab that emitted the event (092943c)

## [0.5.0] - 2026-11-17

### Bug Fixes
- Pass the trigger name to the fire tooltips (4df9972)
- Make chart tooltips readable in dark theme and expose donut labels (3ab884c)
- Stream the group page with the group's own owner filter (06b4cff)
- Return slug_exists when a trigger slug is taken by another owner (3c8f5ac)
- Keep pane list working when default panes cannot be computed (a9b9575)
- Resolve client IP from X-Forwarded-For behind trusted proxies (1c6b757)
- Hide system metadata of foreign public triggers in GET /events (43d01b8)
- Map trigger name unique violations to name_exists (b712b36)
- Hide system metadata from public-only readers on per-trigger reads (06ef4ed)
- Trim the OSP in the deletion use case like the login does (3534961)
- Sanitize SSE events for readers of a third party's public trigger (d2689b0)
- Apply the public quota to authenticated hits on public triggers (a6e9e6c)
- Clamp the client cursor into the scoped events window (5c21072)
- Harden SSE fail-closed, public stats cap, grant revoke (f2d1d63)
- Keep trigger lists rendered when stats or enrichment fail (6f2eb24)
- Stop the events export when the context is cancelled mid-stream (54951ea)
- Name the trigger in the dashboard fire tooltip (b7aee48)
- Truncate trigger timestamps to microseconds at construction (c1aee24)
- Make public batch quota reservation work and serialise it (00f1430)
- Use primary-fg text on primary backgrounds (0e2b2af)
- End the session through one boundary and drop late responses (4e1892d)
- Send the upper bound of a custom range and keep past ranges static (146a7ab)

### Build
- Pin dev and test TimescaleDB to the prod image (c63f78b)

### CI/CD
- Gate the API image push on unit and integration tests (106a119)

### Features
- Apply default Overview panes once per account and scope (05f8df9)
- Live updates on the group page, hide badge without stream (4d2a28e)
- Show a persistent banner on the login page after account deletion (ca7a6b1)
- Paginate events with a (time, id) cursor and list them across a scope (92a09f5)
- Tell a server outage from refused credentials on the auth page (ae3ef34)
- Add per-trigger stats for a scope of triggers (f7b9c65)
- Add owner=all to GET /triggers and GET /groups (b2b3009)
- Load list sparklines with one scoped stats request (833d929)
- Add scoped metadata schema and facets endpoints (3bcaff9)
- Add the All workspaces selector and a workspace field on create (ad244d8)
- Serve the events explorer and group panes from scoped endpoints (549e2cf)
- Follow the active workspace on the events page (11dcdc7)
- Return the caller's role in each GET /tenants element (437d2cc)
- Add `audit orphans` command for tenant-less triggers and groups (a2dabcf)
- Refuse stale trigger updates with optimistic locking (0e0078a)
- Compute pane figures server-side with GET /events/breakdown (bc77c4d)
- Flag partial pane figures when the scope is truncated (2553146)
- Serve hour and weekday breakdowns from an hourly aggregate (02a34c6)
- Drive the Overview from one page range with per-pane override (ef49238)
- Reorder Overview panes by drag and drop and pick half or full width (ceb52ef)
- Edit an Overview pane directly in a single-chart Explore (c3e20f9)
- Delete panes from the UI and re-pin the unpinned ones (065907b)

### Tests
- Wait longer for the cold GeoMap canvas render (1a8c079)

## [0.4.0] - 2026-11-16

### Bug Fixes
- Reject empty trailing target in tenant:member scopes (12f3783)
- Sync bc-* design tokens to BeCounted palette (138f24f)
- Enforce tenant role hierarchy and scope invitation revocation (02c4d75)
- Strip system metadata from public events (da0ccff)
- Subscribe SSE to the account's accessible triggers only (e433d26)
- Close attribution oracles on public event endpoints (ee5efcc)
- Revoke deleted-account credentials + SSE robustness (580bec8)
- Pin triggers.account_id to the trigger owner (378bfd5)
- Backfill sessions.family_id for legacy sessions (2462acf)
- Harden trigger ownership check migration (123a146)
- Make session family backfill deterministic (5a3e76a)
- Harden SSE stream control across instances (fbdcabf)
- Use defined tokens and drop duplicated page containers (b13e525)
- Open organizations from the workspace switcher (ce486b5)
- Add error boundaries so a render throw keeps the shell (e9a1810)
- Feed the dashboard stream from SSE batch events (0632376)
- Expire auth state without user action (edb5ccc)
- Drop removed isAuthenticated from SSE test (4df5ef8)
- Split SSE batch broadcast by source (e4e2658)
- Make lint pass and add web CI quality gate (d6a2301)
- Require tenant read scope on owner-filtered lists (8907954)
- Widen events time column to stop dot overlap (299d16f)
- Update public trigger counter via SSE batch (82849a4)
- Keep events explorer unscoped and harden 403 fallback (bb48d6b)
- Point live stream explorer link to /events (76caf15)
- Commit custom range only on apply (9188b29)
- Refresh expired session on public pages (f16ba01)
- Keep scoped SSE streams out of account-level pushes (53e723b)
- Pin docs sidebar below the header on scroll (660203b)
- Account for footer in docs sidebar height cap (539730d)
- Solder SSE follow-ups after scoped-stream reviews (3a1e6ab)
- Keep select clear option and close footer popover (80d22a3)
- Honour IsUnlimited in Tenant.CanCreateTrigger (c0e196e)
- Keep optimistic public-event increment on settle (40eaf0d)
- Unify session refresh and add a timeout (e8f136e)
- Avoid redundant refresh on stale 401 and dedupe logout (14ebe86)
- Revoke tenant events from unscoped SSE streams (6cb1852)
- Align dashboard header controls on one axis (d679ceb)
- Reconnect SSE after a server-side close and toast once (e4106f8)
- Drop transferred triggers from streams that lost access (1730c66)
- Run trigger revocation off the dispatch loop with a bounded check (0b0c92f)
- Grant access token on concurrent refresh within a grace window (14dfd5d)
- Make refresh rotation atomic and harden the grace path (b3a6eb2)
- Delete organizations atomically and close every member's streams (6a67c21)
- Require manage access to update or delete a trigger (2724e95)
- Return 409 on trigger name conflict when deleting an org (92a0ab4)
- Keep sessions and login history visible on partial errors (3a8834f)
- Make group triggers owner-aware so org groups show tenant data (c759866)
- Bound the CSV export and report mid-stream failures (9635722)
- Cut stuck CSV exports and label the client-side export (eaad565)
- Make GET/PATCH/DELETE /groups/:id owner-aware (4dac1f9)
- Refuse to purge an account whose tenant gained a member (1291d1a)
- Close 3 authz gaps from the BEC-187 review (491d1ff)
- Require tenant manager and tenant:write for org triggers (e9e947d)
- Address round 1 review of server-side facets (2d95c5e)
- Close getGeo in the event repository after the rebase (a4e5f5e)
- Stop DeleteExpired deleting live events across chunks (698080f)

### CI/CD
- Run integration tests in CI (fb835af)
- Harden CI gates against false green (56c9be3)

### Chores
- Session team config and ship-ticket on the team protocol (3ff7919)
- Worker and reviewer on deepseek (a98db07)
- Worker and reviewer on claude subscription, sonnet (77ffe29)
- Clean up after the BEC-87 audit (a2c3bd9)

### Documentation
- Update docs.md + docker.md after docs bundling (008a831)
- Regenerate swagger for public trigger and tenant fields (3141bba)

### Features
- Rework app shell and navigation to design v4 (7dcb6e2)
- Add shared UI component library primitives (fd696be)
- Rework settings to design v4 (2071376)
- Rework dashboard to design v4 (e6fd83a)
- Build organizations section and rework invitation page (5181fa9)
- Rework triggers to design v4 (5f3bdc3)
- Rework public trigger and docs pages to design v4 (f427857)
- Build global events explorer page (8699810)
- Rework groups to design v4 (621f1dc)
- Expose trigger owner and visibility in responses (9344922)
- Show trigger owner and visibility badges (c671933)
- Add Explore pane persistence (f4b84c9)
- Wire Explore panes to the panes API and dashboard (4906fff)
- Add sessions, login history and GeoIP enrichment (f093474)
- Delete account with cascade and OSP confirmation (b586889)
- Bundle repo docs markdown into the in-app docs (dab8615)
- Align plan page on the API plan tiers (15ab308)
- Expose tags and owner on public trigger payloads (1d8107d)
- Expose and persist tenant color and trigger count (0c68d59)
- Align global primitives on the design scale (3f2d3a9)
- Align shell, dashboard, events, settings and docs on the design (1281ad9)
- Rebuild the explore page on the design (4d7f073)
- Complete the trigger detail on the design (20ca412)
- Align organizations on the design (632aeb8)
- Align trigger settings and the create modal on the design (6fe1315)
- Give the group detail its four tabs (8a310a9)
- Use the design logo mark (f51a3a6)
- Share one workspace selection between shell and org pages (0b5a1ea)
- Add owner filter to trigger and group lists (5030e40)
- Add Select and SegmentedControl primitives (dfd362a)
- Align wall trigger cards with KPI cards (0801e46)
- Scope trigger and group lists to active workspace (a9576a5)
- Add ChartControls and useChartControls hook (f68c52b)
- Add dev migrate targets and migration lag warning (aedf2bc)
- Respect max_batch_size when firing events (3303f9a)
- Scope authenticated SSE stream to active workspace (ae7fccd)
- Create resources in the active workspace (a9f2132)
- Apply tenant plan quota to trigger creation (f48cbc3)
- Migrate graph pages to ChartControls (55f38ba)
- Migrate native selects to the shared Select component (28546fb)
- Add GET /groups/:id/geo (851e8ce)
- Show active sessions and login history in security settings (9a05014)
- Paginate the group events tab by cursor (939831d)
- Export trigger events as streamed CSV (f2b5602)
- Make trigger visibility an explicit private|public field (6312c83)
- Render geo map from the dashboard geo endpoints (1f6058e)
- Delete accounts asynchronously and return 202 (781831b)
- Delete account from settings with OSP confirmation (0836f1a)
- Compute explorer facets server-side (4dd07d0)
- Add dev-only seed geo command for GeoMap preview (826ec43)
- Make the map a first-class Explore pane visualization (a25ce3f)

### Refactor
- Single source of truth for scope action validation (2271167)
- Drop dead code and fix timestamp comparison (c00d77f)

### Tests
- Add testcontainers integration test harness (4a71b24)
- Cover the workspace switcher organizations entry (6377b2f)
- Add postgres scoping and cascade integration tests (3b3d9de)
- Cover geoip MaxMind lookup with official fixture (a8aa8ee)
- Cover close-tenant revocation across instances (dd2ed82)
- Fix data race in the refresh token mock and run CI with -race (39dd3de)
- Use the private visibility in the straggler trigger fixture (488656e)
- Roll back to migration 031 in the visibility migration test (d231666)
- Return copies from the invitation mocks (0b22f71)
- Add getGeo to the facets use case repository stub (470dfa5)

## [0.3.0] - 2026-11-15

### Bug Fixes
- Make CLI CSV output deliberate (146885b)
- Require JWT for trigger transfer route (3beed89)
- Restrict trigger transfer to admin/owner and validate target (9d6c634)
- Normalize legacy trigger fields on single-trigger transfer (8a2220a)
- Wire group_id through trigger creation (2606f1e)
- Name required scope in 403 messages (220312a)

### Chores
- Conform Claude Code config to Anthropic recommendations (4de4a17)
- Port Claude workflow patterns from tensai-app (fd1fc66)
- Add Dependabot alert/PR triage to deps skill (9ce76da)

### Documentation
- Rewrite bctl.md to match real CLI code (2eab679)
- Add version section, drop fixed divergences (22901b4)
- Register only displays the OSP, never stores it (7afb7f3)
- Regen swagger (sync /groups + annotation drift) (38787ef)

### Features
- Add bctl CLI (227237f)
- Auto-refresh bctl access token (b452d67)
- Guard JWT-only CLI commands against API key auth (1aff689)
- Use HMAC-SHA256 blind index for OSP lookup (80330d0)
- Expose group:* scopes in API key UI (cd85ace)

### Tests
- Expect 204 No Content on delete handlers (2b11387)

## [0.2.0] - 2026-11-14

### Bug Fixes
- Use bash interpreter for i18n-check hook (f8bfd97)
- Correct auth flow, scope format, and API field names in guides (ed5b448)
- Make DB/Redis internal-only, bind API to 3001 (a3cc45d)
- UUID type cast in quota advisory lock queries (953b188)
- Invitation i18n keys + group trigger counter (a896e25)
- Update group caches on trigger event optimistic updates (19a2f8e)
- Invalidate group caches after trigger events (8a439ff)
- Swagger coverage, error handling, consistency fixes (f531f32)
- Update errors.md — sentinels live in service/ not domain/ (92ddef8)
- Build web image from repo root context (30336bb)

### CI/CD
- Replace per-submodule CI with monorepo CI (c492cb7)

### Chores
- Add design doc, remove stale tool artifacts (9d0f7a1)
- Fix broken symlinks, add AI conventions plan (de166dc)
- Gitignore .claude/workflows/ (5dd1501)

### Documentation
- Add groups + troubleshooting guides, regenerate swagger, fix index (62fe7aa)
- Add reusable test plan (13 sections, 80+ test cases, smoke script) (0509264)
- Update test plan with all results (25+ tested, 3 bugs found) (3cf3643)
- Add group detail tests and bug #4 (trigger count in group view) (5132fb2)
- Add all undocumented API routes to api.md (f423e15)
- Fix env vars, SSE guide, groups guide accuracy (ca481f8)
- Tickets live in Plane perso/BEC (fda32a3)

### Features
- Add AI agent conventions — 11 rules, 6 skills, 1 hook (8f2f916)
- UX fixes — 1 (907a0a7)
- UX fixes — 2 (2e11b45)
- UX fixes — 3 (69a948f)
- UX fixes — 4 (084bc6a)

### Refactor
- Consolidate docs, remove serena (b67c716)
- Remove git submodules, absorb api + web into monorepo (cacaf19)
- Move docker-compose and Caddyfile into docker/ (6f89fdf)
- Remove local Docker registry, all images via CI (2ec94fc)
- Simplify Makefiles (3859554)

## [0.1.1] - 2026-05-28

### Chores
- Bump to c83afd4 — Umami analytics tracking (3859614)

## [0.1.0] - 2026-05-27

### Bug Fixes
- Bump api to 37bd8c1 (migration 022 CONCURRENTLY fix) (b80b44a)

## [0.0.1] - 2026-05-27

### CI/CD
- Gated release + rollback workflows (no PAT) + changelog (5af20bb)

### Chores
- Update subproject commits for api and web modules (bc05594)
- Update api submodule pointer to fb2d037 (69dd2ea)
- Update web submodule pointer and add CLAUDE.md (b0b0903)
- Update web submodule pointer (plan-a task-1) (7298bc9)
- Update web submodule pointer (plan-a docs) (c32d095)
- Update web submodule pointer (plans B+C) (ac7499e)
- Add agents config, claude settings and skills-lock (7af4e16)
- Add stitch design system source of truth and unified screen exports (a923fed)
- Update web submodule pointer (plan-a foundation complete) (8265ee8)
- Update web submodule pointer (fix shadcn token collision) (8ea7246)
- Update web submodule pointer (plan-b components + layout shells) (8f7121d)
- Update web submodule pointer (plan-b review fixes) (8d4d3f3)
- Update web submodule pointer (plan-c sections + pages complete) (9b7a836)
- Update web submodule pointer (plan-c review fixes) (098a50a)
- Add dogfood QA report + update skills-lock (1206bbe)
- Update web submodule pointer (post-dogfood fixes: ISSUE-001,002,003,004) (eb35041)
- Update web submodule pointer (ISSUE-005 i18n + icon migration) (c6426f0)
- Update web submodule pointer (ISSUE-005 + nav dedup DocsPage) (3171e96)
- Update web submodule pointer (SSE events list fix + docs navbar fix) (f0d8856)
- Update web submodule pointer (dogfood fixes: sticky header, live bubble, chart refresh) (78e1e5f)
- Update web submodule pointer (explore header + SSE chart real-time) (f5f53d2)
- Update web submodule pointer (explore spacing fix) (b0fef98)
- Update web submodule pointer (public trigger details redesign) (a0a8b88)
- Add dogfood + frontend skills and session outputs (788e0b0)
- Update web submodule pointer (landing header fix) (63dae71)
- Update web submodule pointer (landing demo + real stats) (4841bb4)
- Update web submodule pointer (pricing anim + clicker feed fixes) (8890cf8)
- Update web submodule pointer (pricing anim double-play fix) (83488d2)
- Update web submodule pointer (pricing card transition-all fix) (3eb2ca1)
- Update web submodule pointer (EventsLog redesign) (ca82ca5)
- Update web submodule pointer (EventsLog redesign + section reorder) (fabc2a2)
- Update web submodule pointer (trigger settings sidebar layout) (139c303)
- Add brainstorm artefacts for EventsLog UX redesign (f908d4d)
- Update web submodule pointer (trigger details header fix) (a550f3e)
- Update web submodule pointer (trigger ID card) (d96eae3)
- Update web submodule pointer (trigger ID card sizing) (53e990b)
- Update web submodule pointer (trigger settings style alignment) (a840ac1)
- Update web submodule pointer (integration guide real URL) (a26c9d3)
- Update web submodule pointer (TS errors clean) (657c655)
- Update web submodule pointer (tech debt cleanup) (2f14682)
- Update web submodule pointer (playground URL fix) (91a5c5a)
- Add project-scoped Claude tools (i18n-sync, submodule-commit, i18n rule, i18n-check hook) (f5cb1bd)
- Update web submodule pointer (i18n coverage for trigger pages) (58e613d)
- Update web submodule pointer (ESLint + Prettier + Vitest + test suite) (cc23d64)
- Update api submodule pointer (trigger groups full implementation) (210a5b7)
- Update web submodule pointer (CreateGroupModal + inline create) (34883f9)
- Update submodule pointers (group fixes) (058b1e2)
- Update api submodule pointer (bctl CLI v1) (c804828)
- Update api submodule pointer (gitignore bin/) (f448c99)
- Update api submodule pointer (gitignore cli binary) (049d2f6)
- Gitignore dogfood-output/ (888cc0f)
- Untrack dogfood-output/ (now gitignored) (a8bdde6)
- Update web submodule pointer (dashboard unified grid + i18n) (a879a5b)
- Update web submodule pointer (trigger limit greying + i18n fix) (0b40d8e)
- Update web submodule pointer (i18n fixes + danger zone dedup) (a9b636b)
- Update api submodule pointer (fail-safe rate limiter for auth) (e916ea4)
- Update web submodule pointer (modal close button hover fix) (411763c)
- Update web submodule pointer (modal close button click target fix) (b648f6d)
- Update web + api submodule pointers (276 new tests) (fc447d3)
- Update web submodule pointer (API client tests BEC-33) (a2bfbdc)
- Add .codex to gitignore (bb48ce9)
- Update api submodule pointer (quota bypass fix BEC-37) (1ed44f9)
- Update api submodule pointer (auth middleware logging BEC-38) (fef8186)
- Update api submodule pointer (timing attack fix BEC-39) (050be10)
- Update api submodule pointer (tenant authz centralization BEC-40) (0d447e8)
- Update api submodule pointer (visibility + color fix BEC-41, BEC-48) (7045685)
- Update api submodule pointer (proxy IP + rate limiter + registration + retention BEC-42/43/44/45) (8bae507)
- Update api submodule pointer (SSE token log stripping BEC-46) (7d6c4bd)
- Update submodule pointers (BEC-47/51/52/53 metadata, SSE refactor, scope parsing, schema perf) (965b4cf)
- Update submodule pointers (Docker hardening, TS strictness, DB indices) (8d36ff5)
- Update web submodule pointer (type alignment + i18n fix BEC-50/55) (af0e92a)
- Update submodule pointers + cookie config (BEC-58) (3c3c481)
- Update api submodule pointer (cookie validation fixes BEC-58) (7264a21)
- Update api submodule pointer (HttpOnly cookie auth handlers) (53e1a7f)
- Update web submodule pointer (cookie-based auth migration) (692ceea)
- Update web submodule pointer (SSE cookie credentials) (d7d5ac6)
- Add node_modules/ to .gitignore (6118415)
- Pin api/web submodules to CI-built main for first release (5471a64)

### Documentation
- Add trigger groups design spec (234c673)
- Update trigger groups spec after triple review (Claude/Codex/Gemini) (5810a68)
- Add bctl CLI design spec (75173e4)
- Update bctl spec after Codex review (553d5bc)
- Update bctl spec after Gemini review (v3) (8a68057)
- Add bctl implementation plan (13 tasks) (f91fce1)
- Add dashboard unified grid design spec (7c8de23)
- Update dashboard unified grid spec after Codex + Gemini review (4a93f95)
- Add dashboard unified grid implementation plan (3 tasks) (a3034c9)

### Features
- Initialize project structure and configuration for Becounted (e9eaf90)
- Add Docker registry configuration and update image references in Makefile and docker-compose (2e64c4a)
- Add configuration for TypeScript and AI service images, update Caddyfile for CloudFlare support (9876859)
- Trigger groups — full implementation (API + Web) (8d6efe5)
- Add bctl skill — CLI reference for Claude Code (d9b1446)


