-- 008_trigger_public_sharing.up.sql
-- Add public sharing fields to triggers and create quota table

-- Add visibility fields to triggers
ALTER TABLE triggers
ADD COLUMN is_public BOOLEAN NOT NULL DEFAULT FALSE,
ADD COLUMN allow_public_events BOOLEAN NOT NULL DEFAULT FALSE;

-- Partial index for efficient public trigger queries
CREATE INDEX idx_triggers_is_public ON triggers (is_public) WHERE is_public = TRUE;

-- Constraint: allow_public_events can only be true if is_public is true
ALTER TABLE triggers
ADD CONSTRAINT chk_public_events_requires_public
CHECK (NOT allow_public_events OR is_public);

-- Table for managing public event quotas per trigger
CREATE TABLE public_event_quotas (
    trigger_id UUID PRIMARY KEY REFERENCES triggers(id) ON DELETE CASCADE,
    hourly_limit INT NOT NULL DEFAULT 0,  -- 0 = unlimited
    daily_limit INT NOT NULL DEFAULT 0,   -- 0 = unlimited
    current_hourly INT NOT NULL DEFAULT 0,
    current_daily INT NOT NULL DEFAULT 0,
    last_hourly_reset TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_daily_reset TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
