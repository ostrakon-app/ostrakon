-- BEC-234: the Overview lets the user reorder panes and pick a half or full width.
-- ADD COLUMN with a constant default is catalog-only on PostgreSQL 11+, no rewrite.
--
-- position: every existing pane gets 0 and the scope listing orders by
-- (pinned DESC, position ASC, created_at ASC), so ties fall back on created_at
-- and the current order is kept without a backfill. A reorder writes dense
-- positions 0..n-1.
-- width: 'half' is the current look of every pane but the map (042 sets it).

ALTER TABLE panes ADD COLUMN IF NOT EXISTS position INTEGER NOT NULL DEFAULT 0;
ALTER TABLE panes ADD COLUMN IF NOT EXISTS width TEXT NOT NULL DEFAULT 'half';
ALTER TABLE panes ADD CONSTRAINT panes_width_check CHECK (width IN ('half', 'full'));

-- updated_at means "last edited" and orders the account-wide pinned list. A
-- layout change (position and/or width only) is not an edit: leave updated_at
-- alone so moving a pane never reshuffles that list nor the edit dates.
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
