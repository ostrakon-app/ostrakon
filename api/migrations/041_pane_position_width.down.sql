-- Restore the 023 version of the trigger function before dropping the columns.
CREATE OR REPLACE FUNCTION update_pane_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

ALTER TABLE panes DROP CONSTRAINT IF EXISTS panes_width_check;
ALTER TABLE panes DROP COLUMN IF EXISTS width;
ALTER TABLE panes DROP COLUMN IF EXISTS position;
