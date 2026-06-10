-- 003_triggers.up.sql
-- Create triggers table (event buckets)

CREATE TABLE triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_triggers_account_name UNIQUE (account_id, name)
);

CREATE INDEX idx_triggers_account_id ON triggers (account_id);
CREATE INDEX idx_triggers_created_at ON triggers (created_at);
