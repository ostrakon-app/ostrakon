-- 027_trigger_account_id_ownership_check.down.sql
-- Drops the invariant only. The normalization is deliberately not reversed:
-- owner_id is authoritative, and the rewritten account_id values are the ones
-- the constraint enforces, so restoring the old values would only reintroduce
-- rows the constraint exists to prevent.

ALTER TABLE triggers DROP CONSTRAINT IF EXISTS chk_triggers_account_id_ownership;
