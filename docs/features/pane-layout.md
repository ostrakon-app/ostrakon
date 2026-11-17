# Pane order and width (BEC-234)

The Overview of a trigger or a group lets the user reorder the pinned panes (drag handle, or the
arrow keys on the handle) and give each pane half or full width.

## Data

- `panes.position INTEGER NOT NULL DEFAULT 0`, `panes.width TEXT NOT NULL DEFAULT 'half'`
  (`CHECK width IN ('half','full')`). Migration 041; 042 sets existing map panes to `full`.
- Scope listing order: `pinned DESC, position ASC, created_at ASC`. Existing panes all have
  position 0, so `created_at` keeps their current order without a backfill.
- A new pane gets `max(position) + 1` in its (account, scope). Default panes get positions 0..n-1
  and the map is `full`.
- `updated_at` means "last edited" and orders `GET /panes/pinned`. The trigger from 041 leaves it
  alone when only `position` and/or `width` change, so layout moves do not reshuffle it.

## API

- `PUT /triggers/:id/panes/order` and `PUT /groups/:id/panes/order`, body `{"pane_ids": [...]}`.
  Writes positions 0..n-1 in one transaction and returns the scope's panes in the new order.
  - 400: empty list, more than 100 ids, duplicate id.
  - 403: the account cannot read the scope (same check as listing).
  - 404: an id is unknown, owned by another account, or on another scope. Nothing is written.
  - Panes not in the list keep their position (the web client sends every pinned pane).
- `PATCH /panes/:id` accepts `width` (`half` | `full`, 400 otherwise).
- `PaneResponse` has `position` and `width`.

## Web

- `@dnd-kit/core` + `sortable` + `utilities`, pointer sensor on a dedicated handle only (the card
  and its chart stay free for chart interactions). No keyboard sensor: ArrowUp/Left and
  ArrowDown/Right on the focused handle move the pane one place, and focus returns to the handle.
- Reorder and width are optimistic (React Query cache) with rollback and a toast on error.
- Below `sm` the grid is one column: every pane is full width, order respected, and the width
  toggle is hidden. The account-wide pinned list (no scope) has no handle, only the width toggle.
