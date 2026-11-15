# Changelog

All notable changes to becounted are documented here.
This project adheres to [Semantic Versioning](https://semver.org).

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


