-- BEC-250: since 043 every saved pane is pinned (a pane exists iff it is shown in
-- the Overview), so the column carries no information.
-- The pane_updated_at trigger function (041) compares NEW.pinned: it must stop
-- reading the column before the column goes, or every UPDATE on panes fails.
-- Same rule as 041: a layout change (position and/or width only) is not an edit.
-- Dropping the column also drops the partial index idx_panes_pinned, which only
-- served the pinned filter. DROP COLUMN fires no UPDATE trigger, updated_at stays.
-- Rolling deploy: pre-044 code still reads and writes `pinned`, so run this
-- migration only once the API that no longer references it is live (same release
-- as the web).

CREATE OR REPLACE FUNCTION update_pane_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    IF (NEW.name, NEW.config, NEW.scope_type, NEW.scope_id)
        IS NOT DISTINCT FROM (OLD.name, OLD.config, OLD.scope_type, OLD.scope_id)
       AND (NEW.position IS DISTINCT FROM OLD.position OR NEW.width IS DISTINCT FROM OLD.width) THEN
        RETURN NEW;
    END IF;
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP INDEX IF EXISTS idx_panes_pinned;
ALTER TABLE panes DROP COLUMN IF EXISTS pinned;
