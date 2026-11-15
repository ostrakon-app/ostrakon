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
-- CASCADE rather than RESTRICT: RESTRICT would also block the explicit trigger
-- cleanup in AccountRepository.DeleteAccount and the 019 rollback.
--
-- NOT VALID then VALIDATE: adding the constraint takes ACCESS EXCLUSIVE only for
-- the catalog update, VALIDATE scans under SHARE UPDATE EXCLUSIVE without
-- blocking writes.

-- Normalize rows written before the invariant existed. owner_id is
-- authoritative; account_id is its mirror. The EXISTS guard keeps the update
-- from pointing account_id at a dangling owner_id (which would break the FK).
UPDATE triggers
SET account_id = owner_id
WHERE owner_type = 'account'
  AND account_id <> owner_id
  AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = triggers.owner_id);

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
) NOT VALID;

ALTER TABLE triggers VALIDATE CONSTRAINT chk_triggers_account_id_ownership;
