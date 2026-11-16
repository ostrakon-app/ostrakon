-- Default Overview panes: remembers which (account, scope) already received
-- its default panes, so an account that deletes them never sees them come back.
-- The PK is the arbiter of the once-only, concurrency-safe application
-- (INSERT ... ON CONFLICT DO NOTHING). No CONCURRENTLY: new empty table inside
-- the implicit migration transaction.

CREATE TABLE IF NOT EXISTS pane_defaults_applied (
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    scope_type TEXT NOT NULL,
    scope_id UUID NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, scope_type, scope_id),
    CONSTRAINT pane_defaults_applied_scope_type_check CHECK (scope_type IN ('trigger', 'group'))
);

-- Serves the scope cleanup in delete_panes_for_scope() (the PK leads with account_id).
CREATE INDEX IF NOT EXISTS idx_pane_defaults_applied_scope ON pane_defaults_applied (scope_type, scope_id);

-- scope_id is polymorphic: no foreign key cascades the trace away with its
-- trigger or group. Extend the existing scope cleanup (023) to drop it too.
-- Every path that deletes a trigger or group (tenant deletion, account purge,
-- trigger/group delete) fires this trigger.
CREATE OR REPLACE FUNCTION delete_panes_for_scope()
RETURNS TRIGGER AS $$
BEGIN
    DELETE FROM panes WHERE scope_type = TG_ARGV[0] AND scope_id = OLD.id;
    DELETE FROM pane_defaults_applied WHERE scope_type = TG_ARGV[0] AND scope_id = OLD.id;
    RETURN OLD;
END;
$$ LANGUAGE plpgsql;
