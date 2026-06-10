-- 008_trigger_public_sharing.down.sql
-- Revert public sharing fields from triggers

DROP TABLE IF EXISTS public_event_quotas;

ALTER TABLE triggers DROP CONSTRAINT IF EXISTS chk_public_events_requires_public;
DROP INDEX IF EXISTS idx_triggers_is_public;
ALTER TABLE triggers DROP COLUMN IF EXISTS allow_public_events;
ALTER TABLE triggers DROP COLUMN IF EXISTS is_public;
