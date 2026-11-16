-- Restore the 023 version of the scope cleanup before dropping the table.
CREATE OR REPLACE FUNCTION delete_panes_for_scope()
RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM panes WHERE scope_type = TG_ARGV[0] AND scope_id = OLD.id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

DROP TABLE IF EXISTS pane_defaults_applied;
