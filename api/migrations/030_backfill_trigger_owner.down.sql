-- 030_backfill_trigger_owner.down.sql
-- No-op: the backfill cannot be reversed. owner_type/owner_id are NOT NULL and
-- authoritative; restoring a NULL/empty owner would reintroduce rows the
-- owner-only list queries no longer read. The deprecated account_id column is
-- left in place.

SELECT 1;
