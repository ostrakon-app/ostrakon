DROP INDEX IF EXISTS idx_auth_identities_account_id;
DROP TABLE IF EXISTS auth_identities;

DROP INDEX IF EXISTS idx_accounts_email_lower;
DROP INDEX IF EXISTS idx_accounts_username_lower;

ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS passphrase_hash TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS passphrase_blind_index VARCHAR(64);

ALTER TABLE accounts
    ALTER COLUMN passphrase_hash DROP DEFAULT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_blind_index
    ON accounts (passphrase_blind_index)
    WHERE passphrase_blind_index IS NOT NULL;

ALTER TABLE accounts
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS email,
    DROP COLUMN IF EXISTS username;
