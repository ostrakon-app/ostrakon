-- Data migration (BEC-249): a pane now exists if and only if it is shown in the
-- Overview, so the "saved but not pinned" state goes away. Every unpinned pane is
-- re-pinned (nothing is lost) and placed after the pinned panes of its
-- (account, scope), in creation order: position = max pinned position + 1, +2...
-- Panes that are already pinned keep their position.
-- The pane_updated_at trigger is paused: a re-pin is not an edit, and without
-- this every re-pinned pane would jump to the top of the account-wide pinned list
-- (updated_at DESC) and show a "last edited" date equal to this migration.
-- The table is tiny (one row per saved pane), so the brief table lock is harmless.

ALTER TABLE panes DISABLE TRIGGER pane_updated_at;
UPDATE panes p
SET pinned = true,
    position = COALESCE(m.max_position, -1) + r.rn
FROM (
    SELECT id, account_id, scope_type, scope_id,
           ROW_NUMBER() OVER (
               PARTITION BY account_id, scope_type, scope_id
               ORDER BY created_at, id
           ) AS rn
    FROM panes
    WHERE NOT pinned
) r
LEFT JOIN (
    SELECT account_id, scope_type, scope_id, MAX(position) AS max_position
    FROM panes
    WHERE pinned
    GROUP BY account_id, scope_type, scope_id
) m USING (account_id, scope_type, scope_id)
WHERE p.id = r.id;
ALTER TABLE panes ENABLE TRIGGER pane_updated_at;
