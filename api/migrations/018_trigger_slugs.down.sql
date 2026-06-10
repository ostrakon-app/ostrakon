-- 018_trigger_slugs.down.sql
-- Remove slug field from triggers

DROP INDEX IF EXISTS idx_triggers_public_slug;
DROP INDEX IF EXISTS idx_triggers_slug_unique;
ALTER TABLE triggers DROP COLUMN IF EXISTS slug;

-- Note: Cannot remove 'system' from owner_type enum in PostgreSQL
-- This is a known limitation of PostgreSQL enums
