-- 014_trigger_event_mode.down.sql
-- Remove event_mode and max_batch_size from triggers

-- Drop constraints
ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS chk_max_batch_size_positive,
DROP CONSTRAINT IF EXISTS chk_max_batch_size_limit;

-- Drop index
DROP INDEX IF EXISTS idx_triggers_event_mode;

-- Drop columns
ALTER TABLE triggers
DROP COLUMN IF EXISTS event_mode,
DROP COLUMN IF EXISTS max_batch_size;

-- Drop enum type
DROP TYPE IF EXISTS event_mode;
