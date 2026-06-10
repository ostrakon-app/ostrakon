-- 009_remove_is_public.down.sql
-- Restore is_public column

-- Drop the tag-based index
DROP INDEX IF EXISTS idx_triggers_public_tag;

-- Add back is_public column
ALTER TABLE triggers
ADD COLUMN is_public BOOLEAN NOT NULL DEFAULT FALSE;

-- Restore the is_public index
CREATE INDEX idx_triggers_is_public ON triggers (is_public) WHERE is_public = TRUE;

-- Restore the constraint
ALTER TABLE triggers
ADD CONSTRAINT chk_public_events_requires_public
CHECK (NOT allow_public_events OR is_public);

-- Set is_public = TRUE for triggers that have the "public" tag
UPDATE triggers SET is_public = TRUE WHERE 'public' = ANY(tags);
