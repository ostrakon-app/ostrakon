# Trigger Groups — Design Spec

## Summary

Add a "Group" concept to BeCounted that lets users group triggers together. A group is a first-class entity with its own name, color, and icon. On the dashboard, groups appear as aggregated cards alongside ungrouped triggers. Clicking a group card opens a dedicated page with combined stats and member triggers.

**Scope (phase 1):** Organizational grouping + aggregated stats. The model is designed to support future phases (cross-trigger correlations, inter-trigger rules) without schema changes.

## Data Model

### New table: `groups`

| Column | Type | Constraints |
|--------|------|-------------|
| `id` | UUID | PK, default gen_random_uuid() |
| `name` | VARCHAR(100) | NOT NULL |
| `color` | VARCHAR(7) | NOT NULL, hex format (#ff5733) |
| `icon` | VARCHAR(50) | NOT NULL |
| `owner_type` | VARCHAR(20) | NOT NULL, one of `account`, `tenant` |
| `owner_id` | UUID | NOT NULL |
| `created_at` | TIMESTAMPTZ | NOT NULL, default now() |
| `updated_at` | TIMESTAMPTZ | NOT NULL, default now() |

Unique constraint: `(owner_type, owner_id, name)` — no duplicate group names per owner.

Index: `idx_groups_owner` on `(owner_type, owner_id)`.

Auto-update trigger: PL/pgSQL function `update_group_updated_at()` (same pattern as `update_trigger_updated_at()` in migration 012).

**Ownership model:** Aligned with the trigger ownership model (`owner_type`/`owner_id`). A group can only contain triggers with the same `(owner_type, owner_id)`. This constraint is enforced at service layer — assigning a trigger to a group with a different owner returns a 400 error.

### Modified table: `triggers`

| Column | Type | Constraints |
|--------|------|-------------|
| `group_id` | UUID | FK → groups, nullable, ON DELETE SET NULL |

Index: `idx_triggers_group_id` on `group_id`.

**Relationship:** One-to-many. A trigger belongs to 0 or 1 group. Deleting a group orphans its triggers (SET NULL).

## API Endpoints

### Scopes

New scope resource `group` with the following permissions:

| Scope | Description |
|-------|-------------|
| `group:read:*` | List and get group details |
| `group:manage:*` | Create, update, delete groups |
| `group:stats:*` | Access group aggregated stats |

API keys must have the relevant scope. JWT-authenticated users have implicit access to their own groups (same pattern as triggers).

### Group CRUD

| Method | Route | Scope | Description |
|--------|-------|-------|-------------|
| `GET` | `/api/v1/groups` | `group:read` | List groups for authenticated owner |
| `POST` | `/api/v1/groups` | `group:manage` | Create a group (name, color, icon) |
| `GET` | `/api/v1/groups/:id` | `group:read` | Group detail |
| `PATCH` | `/api/v1/groups/:id` | `group:manage` | Update name/color/icon |
| `DELETE` | `/api/v1/groups/:id` | `group:manage` | Delete group (triggers become orphans) |

### Group stats & members

| Method | Route | Scope | Description |
|--------|-------|-------|-------------|
| `GET` | `/api/v1/groups/:id/stats` | `group:stats` | Aggregated stats via single SQL query across all group triggers. Same params as trigger stats: from, to, interval, filter |
| `GET` | `/api/v1/groups/:id/triggers` | `group:read` | List triggers in the group with individual stats |

### Trigger assignment

No dedicated endpoint. Use existing `PATCH /api/v1/triggers/:id` with `{ "group_id": "<uuid>" }` to assign or `{ "group_id": null }` to remove.

The `UpdateTriggerRequest` DTO adds `GroupID **uuid.UUID` (double pointer, same pattern as `Slug`, `Color`, `Description`) to distinguish "not sent" from "explicitly null" (ungroup). The PATCH handler guard condition and error message are updated to include `group_id` in the accepted fields list.

Service-layer validation: the trigger and target group must share the same `(owner_type, owner_id)`. Mismatched ownership returns 400 `invalid_request`.

## Backend Architecture

Follows existing hexagonal pattern.

### Domain

`internal/core/domain/group.go`:
- Entity `Group`: ID, Name, Color, Icon, OwnerType, OwnerID, CreatedAt, UpdatedAt

`internal/core/domain/trigger.go` (modified):
- Add field `GroupID *uuid.UUID`

`internal/core/domain/scope.go` (modified):
- Add `group` resource scopes

### Port

`internal/core/port/repository.go`:
- Interface `GroupRepository`: Create, GetByID, GetByOwner(ownerType, ownerID), Update, Delete

`internal/core/port/repository.go` (modified):
- Add `GetStatsByTriggerIDs(ctx, triggerIDs []uuid.UUID, from, to, interval, filter)` to `EventRepository` — single SQL query with `WHERE trigger_id = ANY($1)`, returns `GroupStatsResult`
- New `GroupStatsResult`: GroupID, From, To, Total, Buckets[] (no TriggerID field — semantically distinct from single-trigger stats)

### Service

`internal/core/service/group.go`:
- `GroupService`: CRUD + validation (unique name per owner, valid hex color, non-empty icon, ownership matching)
- Aggregated stats: calls `EventRepository.GetStatsByTriggerIDs` with all member trigger IDs — single DB round-trip, no N+1

### Handler

`internal/adapter/api/handler/group.go`:
- DTOs in `dto/group.go`
- Scoped middleware: `RequireScope("group:read")`, `RequireScope("group:manage")`, `RequireScope("group:stats")`
- Ownership check: group must belong to the authenticated owner (same 404-on-forbidden pattern as triggers)

### Trigger modification

- `UpdateTriggerRequest` adds `GroupID **uuid.UUID` (double pointer pattern)
- PATCH handler guard condition updated to include `GroupID`
- `TriggerService.Update` validates group ownership match before persisting

### Testing

- Mock `GroupRepository` added to `internal/testing/mock/repository.go`
- Service tests for: CRUD, ownership validation, cross-owner assignment rejection
- Handler tests for: scope enforcement, group_id assignment via trigger PATCH

## Frontend

### Domain entity changes

`web/src/domain/entities/Trigger.ts`:
- Add `groupId?: string | null` to `Trigger` interface

`web/src/infrastructure/api/triggerApi.ts`:
- Add `group_id` to `APITriggerResponse`
- Map to `groupId` in `mapApiTriggerToDomain`

### New pages

| Route | Component | Content |
|-------|-----------|---------|
| `#/groups/:id` | `GroupDetailsPage` | Header (name, icon, color), aggregated stats (total events, combined sparkline), time range selector, grid of member trigger cards |
| `#/groups/:id/settings` | `GroupSettingsPage` | Edit name/color/icon, manage member triggers (add/remove), delete group |

Routes added to `App.tsx` and page barrel exports in `web/src/presentation/pages/index.ts`.

### Dashboard changes

The dashboard grid becomes a mix of:
- **GroupCard** (new): icon + group name, aggregated event count, combined sparkline, member count badge. Click → `#/groups/:id`
- **TriggerCard** (existing, unchanged): displayed only for triggers without a group

Display order: groups first (sorted by total event count descending), then orphan triggers (existing sort).

### New components

- `GroupCard` — dashboard summary card
- `GroupDetailsPage` / `GroupSettingsPage`
- `GroupForm` — create/edit form (reused in create dialog + settings)
- `TriggerGroupSelector` — dropdown in trigger settings to assign to a group

### Modified components

- `DashboardPage` — fetch groups alongside triggers, render GroupCards
- `TriggerSettingsPage` — add TriggerGroupSelector
- `CreateTriggerPage` — optional group selection at creation time (added to `CreateTriggerRequest` DTO)

### Data layer

- `GroupRepository` interface + API implementation in `infrastructure/`
- Hooks: `useGroups()`, `useGroup(id)`, `useGroupStats(id, params)`
- i18n: `groups` namespace registered in `web/src/shared/i18n/index.ts` (en + fr), parity enforced

## SSE & Real-time

No backend SSE changes. Real-time updates on GroupCard handled client-side:

- Dashboard already subscribes to the global event stream (`/api/v1/events/stream`)
- When an event arrives for a trigger belonging to a group, the frontend increments the GroupCard counter and updates the sparkline
- `GroupDetailsPage` subscribes to the same global stream, filters on member trigger_ids
- Mapping `trigger_id → groupId` derived from the triggers query cache. If the triggers query hasn't resolved yet when an SSE event arrives, the event is applied to the trigger cache only — the GroupCard picks it up on next render when both caches are populated. No silent data loss.

## Migration

Migration `021_trigger_groups` (up/down pair):

**Up:**
1. `CREATE TABLE groups` with columns as defined above
2. Unique constraint on `(owner_type, owner_id, name)`
3. Index `idx_groups_owner` on `(owner_type, owner_id)`
4. PL/pgSQL function `update_group_updated_at()` + trigger on groups table (same pattern as migration 012)
5. `ALTER TABLE triggers ADD COLUMN group_id UUID REFERENCES groups(id) ON DELETE SET NULL`
6. `CREATE INDEX idx_triggers_group_id ON triggers(group_id)`

**Down:** drop trigger function, drop index, drop column, drop table.

## Future extensibility (not in scope, but accounted for)

- **Phase B:** Group detail page gets correlation charts, cross-trigger timeline, metadata comparison across triggers
- **Phase C:** Inter-trigger rules (e.g., "when trigger A fires, start a timer until trigger B fires, compute duration")
- **Many-to-many:** If needed later, replace the FK with a join table — the API surface stays the same, only the storage layer changes
