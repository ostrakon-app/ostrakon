-- 009_remove_is_public.up.sql
-- Remove is_public column - public triggers are now determined by having the "public" tag

-- Drop the constraint that depends on is_public
ALTER TABLE triggers DROP CONSTRAINT IF EXISTS chk_public_events_requires_public;

-- Drop the index on is_public
DROP INDEX IF EXISTS idx_triggers_is_public;

-- Remove the is_public column
ALTER TABLE triggers DROP COLUMN IF EXISTS is_public;

-- Create a partial GIN index for efficient queries on triggers with "public" tag
CREATE INDEX idx_triggers_public_tag ON triggers USING GIN (tags) WHERE 'public' = ANY(tags);
