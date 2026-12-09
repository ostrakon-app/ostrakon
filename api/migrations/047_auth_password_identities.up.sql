-- OST-396: replace OSP columns with username/email + nullable password_hash on
-- accounts, and add auth_identities for future OIDC/SSO providers.
-- NOTE: no CONCURRENTLY (migrations run inside a transaction; see 022/033).

ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS username TEXT,
    ADD COLUMN IF NOT EXISTS email TEXT,
    ADD COLUMN IF NOT EXISTS password_hash TEXT;

DROP INDEX IF EXISTS idx_accounts_blind_index;

ALTER TABLE accounts
    DROP COLUMN IF EXISTS passphrase_blind_index,
    DROP COLUMN IF EXISTS passphrase_hash;

CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_username_lower
    ON accounts (LOWER(username))
    WHERE username IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_accounts_email_lower
    ON accounts (LOWER(email))
    WHERE email IS NOT NULL;

CREATE TABLE IF NOT EXISTS auth_identities (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id  UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    provider    TEXT NOT NULL,
    subject     TEXT NOT NULL,
    email       TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, subject)
);

CREATE INDEX IF NOT EXISTS idx_auth_identities_account_id
    ON auth_identities (account_id);

-- Allow password_change audit events while keeping 'rotate' for historical rows.
ALTER TABLE login_events
    DROP CONSTRAINT IF EXISTS login_events_event_type_check;

ALTER TABLE login_events
    ADD CONSTRAINT login_events_event_type_check
        CHECK (event_type IN ('register', 'login', 'logout', 'rotate', 'password_change', 'revoke'));
