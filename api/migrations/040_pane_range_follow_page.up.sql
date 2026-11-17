-- Data migration (BEC-233): a pane range is now an optional override of the page
-- range. Every existing pane persisted a range it never chose explicitly (the
-- builder or the default panes filled it in), so they all go back to "follow the
-- page": the key is dropped, which the API reads as no override.
-- The pane_updated_at trigger is paused so the pinned order (updated_at DESC) and
-- the "last edited" dates do not collapse to this migration's timestamp.
-- The table is tiny (one row per saved pane), so the brief table lock is harmless.

ALTER TABLE panes DISABLE TRIGGER pane_updated_at;
UPDATE panes SET config = config - 'range' WHERE config ? 'range';
ALTER TABLE panes ENABLE TRIGGER pane_updated_at;
