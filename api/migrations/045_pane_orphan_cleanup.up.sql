-- Data migration (BEC-296): remove panes whose trigger or group no longer exists.
-- panes.scope_id is polymorphic and has no foreign key. The delete trigger
-- (023, extended in 034) removes the panes of a scope when it goes, but panes
-- created or left behind outside that path (a scope removed while the trigger
-- was not in place, a pane created for a scope deleted concurrently) point at
-- nothing and show as broken cards. Idempotent: a re-run finds no orphan.
-- The traces in pane_defaults_applied are left alone: they are keyed on the same
-- scope but hold no user content and are not rendered.
-- Pairs with no schema change. The table is tiny (one row per saved pane), so
-- the brief row locks are harmless. updated_at is irrelevant: rows are deleted.

DELETE FROM panes p
WHERE (p.scope_type = 'trigger'
       AND NOT EXISTS (SELECT 1 FROM triggers t WHERE t.id = p.scope_id))
   OR (p.scope_type = 'group'
       AND NOT EXISTS (SELECT 1 FROM groups g WHERE g.id = p.scope_id));
