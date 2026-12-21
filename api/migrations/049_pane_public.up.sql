-- OST-427: a pane of a trigger can be shown to anonymous visitors of a public trigger,
-- per pane, by opt-in (OST-369). Every existing pane stays private.
-- ADD COLUMN with a constant default is catalog-only on PostgreSQL 11+, no rewrite.
-- No index: public panes are read through idx_panes_scope (scope_type, scope_id).
-- The pane_updated_at trigger (044) sets updated_at when the column changes: making a
-- pane public or private counts as an edit.
-- Rolling deploy: pre-049 code never selects the column, so the migration can run
-- before the API that reads it is live.

ALTER TABLE panes ADD COLUMN IF NOT EXISTS public BOOLEAN NOT NULL DEFAULT FALSE;
