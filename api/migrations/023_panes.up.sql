-- Explore panes: persisted chart configurations attached to a trigger or group.
-- No CONCURRENTLY: golang-migrate runs the file inside an implicit transaction,
-- and the table is new/empty so index builds take no meaningful lock.

CREATE TABLE IF NOT EXISTS panes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL,
    scope_id UUID NOT NULL,
    name TEXT NOT NULL,
    config JSONB NOT NULL DEFAULT '{}'::jsonb,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT panes_scope_type_check CHECK (scope_type IN ('trigger', 'group'))
);

CREATE INDEX IF NOT EXISTS idx_panes_account_id ON panes (account_id);
CREATE INDEX IF NOT EXISTS idx_panes_scope ON panes (scope_type, scope_id);
-- Serves ListPinnedByAccount without scanning unpinned rows.
CREATE INDEX IF NOT EXISTS idx_panes_pinned ON panes (account_id, updated_at DESC) WHERE pinned;

-- Keep updated_at authoritative in the database (same convention as groups).
CREATE OR REPLACE FUNCTION update_pane_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER pane_updated_at
    BEFORE UPDATE ON panes
    FOR EACH ROW
    EXECUTE FUNCTION update_pane_updated_at();

-- scope_id is polymorphic (trigger or group), so a foreign key cannot enforce
-- it. Clean up panes when their scope row is deleted instead.
CREATE OR REPLACE FUNCTION delete_panes_for_scope()
RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM panes WHERE scope_type = TG_ARGV[0] AND scope_id = OLD.id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_delete_panes
    AFTER DELETE ON triggers
    FOR EACH ROW
    EXECUTE FUNCTION delete_panes_for_scope('trigger');

CREATE TRIGGER group_delete_panes
    AFTER DELETE ON groups
    FOR EACH ROW
    EXECUTE FUNCTION delete_panes_for_scope('group');
