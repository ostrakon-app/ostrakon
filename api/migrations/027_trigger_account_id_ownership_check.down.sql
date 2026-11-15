-- 027_trigger_account_id_ownership_check.down.sql
-- Drops the invariant only. The normalization above is not reversed: owner_id
-- is authoritative, and restoring the old account_id values would reintroduce
-- the inconsistent rows the constraint exists to prevent.

ALTER TABLE triggers DROP CONSTRAINT IF EXISTS chk_triggers_account_id_ownership;
