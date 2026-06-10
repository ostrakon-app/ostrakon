-- Table for storing trigger access grants (collaboration)
CREATE TABLE trigger_access (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,
    subject_type TEXT NOT NULL CHECK (subject_type IN ('account', 'api_key')),
    subject_id UUID NOT NULL,
    permissions TEXT[] NOT NULL DEFAULT '{}',
    granted_by UUID NOT NULL REFERENCES accounts(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Each subject can only have one access entry per trigger
    CONSTRAINT unique_trigger_subject UNIQUE (trigger_id, subject_type, subject_id)
);

-- Index for looking up access by trigger
CREATE INDEX idx_trigger_access_trigger_id ON trigger_access(trigger_id);

-- Index for looking up all triggers a subject has access to
CREATE INDEX idx_trigger_access_subject ON trigger_access(subject_type, subject_id);

-- Comment on permissions
COMMENT ON COLUMN trigger_access.permissions IS 'Array of permissions: read, hit, manage';
