-- Re-adds the column as it stands after 043: every pane pinned. The previous
-- unpinned state is not recoverable (see 043 down). The trigger function goes
-- back to the 041 version, which compares pinned.
ALTER TABLE panes ADD COLUMN IF NOT EXISTS pinned BOOLEAN NOT NULL DEFAULT TRUE;
CREATE INDEX IF NOT EXISTS idx_panes_pinned ON panes (account_id, updated_at DESC) WHERE pinned;

CREATE OR REPLACE FUNCTION update_pane_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    IF (NEW.name, NEW.config, NEW.pinned, NEW.scope_type, NEW.scope_id)
        IS NOT DISTINCT FROM (OLD.name, OLD.config, OLD.pinned, OLD.scope_type, OLD.scope_id)
       AND (NEW.position IS DISTINCT FROM OLD.position OR NEW.width IS DISTINCT FROM OLD.width) THEN
        RETURN NEW;
    END IF;
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
