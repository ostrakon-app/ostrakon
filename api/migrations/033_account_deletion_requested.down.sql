DROP INDEX IF EXISTS idx_accounts_deletion_requested;
ALTER TABLE accounts DROP COLUMN IF EXISTS deletion_requested_at;
