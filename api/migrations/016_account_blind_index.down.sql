-- Remove blind index column
DROP INDEX IF EXISTS idx_accounts_blind_index;
ALTER TABLE accounts DROP COLUMN IF EXISTS passphrase_blind_index;