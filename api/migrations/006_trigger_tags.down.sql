-- 006_trigger_tags.down.sql
-- Remove tags column from triggers table

DROP INDEX IF EXISTS idx_triggers_tags;
ALTER TABLE triggers DROP COLUMN IF EXISTS tags;
