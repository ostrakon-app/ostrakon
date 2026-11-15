-- 027_trigger_account_id_ownership_check.up.sql
-- Pin the deprecated triggers.account_id mirror to the trigger owner.
--
-- Ownership moved to owner_type/owner_id in 012, but account_id kept its
-- REFERENCES accounts(id) ON DELETE CASCADE from 003. Deleting an account
-- therefore deletes every trigger whose account_id is that account, including
-- tenant- or system-owned rows that happen to carry a real account there.
-- Today the code keeps those rows on the reserved zero account (019) and resets
-- account_id on transfer (TenantService.TransferTriggerToAccount), so nothing
-- is lost yet, but no constraint stops a future path from writing the creator's
-- account_id on a tenant trigger.
--
-- The CHECK makes the mirror an invariant, so the cascade can only ever remove
-- the deleted account's own triggers:
--   * account-owned  -> account_id = owner_id
--   * tenant/system  -> account_id = the reserved zero account
-- Deleting the zero account would still cascade, but that is the reserved
-- system account and AuthService.DeleteAccount refuses uuid.Nil. The FK stays
-- CASCADE: with the invariant in place it only reaches the account's own
-- triggers, and RESTRICT would break AccountRepository.Delete, which deletes
-- the account row without removing its triggers first.
--
-- Lock: golang-migrate sends the whole file as one Exec, which pgx runs through
-- the simple protocol, so all statements share one implicit transaction and the
-- ACCESS EXCLUSIVE lock taken by ADD CONSTRAINT is held until the validating
-- scan finishes. Acceptable here: triggers holds one row per trigger (same
-- reasoning as 024/026). Split the constraint into its own migration if the
-- table ever grows large.

-- Normalize rows written before the invariant existed. owner_id is
-- authoritative; account_id is its mirror.

-- A dangling owner_id (no accounts row) cannot be mirrored into account_id
-- without breaking the FK. Fall back to account_id: the FK guarantees it is a
-- live account, and it is the only remaining reference for the row.
UPDATE triggers
SET owner_id = account_id
WHERE owner_type = 'account'
  AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.id = triggers.owner_id);

UPDATE triggers
SET account_id = owner_id
WHERE owner_type = 'account'
  AND account_id <> owner_id;

UPDATE triggers
SET account_id = '00000000-0000-0000-0000-000000000000'::uuid
WHERE owner_type IN ('tenant', 'system')
  AND account_id <> '00000000-0000-0000-0000-000000000000'::uuid;

ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS chk_triggers_account_id_ownership;

ALTER TABLE triggers
ADD CONSTRAINT chk_triggers_account_id_ownership
CHECK (
    (owner_type = 'account' AND account_id = owner_id)
    OR (
        owner_type IN ('tenant', 'system')
        AND account_id = '00000000-0000-0000-0000-000000000000'::uuid
    )
);
