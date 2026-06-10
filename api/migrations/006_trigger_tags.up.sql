-- 006_trigger_tags.up.sql
-- Add tags column to triggers table

ALTER TABLE triggers ADD COLUMN tags TEXT[] NOT NULL DEFAULT '{}';

-- Create GIN index for efficient array overlap queries (filtering by tags)
CREATE INDEX idx_triggers_tags ON triggers USING GIN (tags);
