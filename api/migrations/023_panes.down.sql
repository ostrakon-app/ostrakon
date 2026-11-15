DROP TRIGGER IF EXISTS group_delete_panes ON groups;
DROP TRIGGER IF EXISTS trigger_delete_panes ON triggers;
DROP FUNCTION IF EXISTS delete_panes_for_scope();

DROP TRIGGER IF EXISTS pane_updated_at ON panes;
DROP FUNCTION IF EXISTS update_pane_updated_at();

DROP TABLE IF EXISTS panes;
