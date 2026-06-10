-- Table for storing trigger invitation tokens
CREATE TABLE trigger_invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    permissions TEXT[] NOT NULL,
    created_by UUID NOT NULL REFERENCES accounts(id),
    expires_at TIMESTAMPTZ NOT NULL,
    used_by UUID REFERENCES accounts(id),
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for token lookup (most common operation)
CREATE INDEX idx_trigger_invitations_token ON trigger_invitations(token);

-- Index for listing invitations by trigger
CREATE INDEX idx_trigger_invitations_trigger_id ON trigger_invitations(trigger_id);

-- Index for cleanup of expired invitations
CREATE INDEX idx_trigger_invitations_expires_at ON trigger_invitations(expires_at) WHERE used_at IS NULL;
