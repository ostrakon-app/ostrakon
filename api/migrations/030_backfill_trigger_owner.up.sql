-- 030_backfill_trigger_owner.up.sql
-- Defensive backfill of the deprecated triggers.account_id mirror into the
-- owner columns for any row whose owner was never resolved.
--
-- Owner-scoped trigger lists read only owner_type/owner_id (the legacy
-- "OR account_id = $1" clause was removed from the repository queries), so a
-- row without a usable owner would silently disappear from every account list.
-- In practice this cannot happen: 012 set owner_type NOT NULL DEFAULT 'account'
-- and backfilled owner_id, and 027 pins account_id to owner_id for account-owned
-- rows. The statement is a no-op on a database that applied those migrations.
--
-- owner_type is an enum, so the empty-string test compares the text form; both
-- predicates are false on a valid row and the UPDATE touches nothing, which
-- keeps re-runs idempotent.

UPDATE triggers
SET owner_type = 'account',
    owner_id = account_id
WHERE owner_type IS NULL
   OR owner_type::text = '';
