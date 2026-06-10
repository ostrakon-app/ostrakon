-- 005_events.up.sql
-- Create events hypertable (TimescaleDB)

CREATE TABLE events (
    time TIMESTAMPTZ NOT NULL,
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,
    metadata JSONB NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ NOT NULL
);

-- Transform to TimescaleDB hypertable
-- Note: Requires TimescaleDB extension to be enabled
-- Run: CREATE EXTENSION IF NOT EXISTS timescaledb;
SELECT create_hypertable('events', 'time', if_not_exists => TRUE);

-- Index for metadata queries (GIN for JSONB containment)
CREATE INDEX idx_events_metadata ON events USING GIN (metadata);

-- Index for trigger lookups
CREATE INDEX idx_events_trigger_id ON events (trigger_id, time DESC);

-- Index for retention cleanup job
CREATE INDEX idx_events_expires_at ON events (expires_at);
