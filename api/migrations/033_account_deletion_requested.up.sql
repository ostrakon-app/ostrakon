-- Account deletion is asynchronous: DELETE /auth/account stamps this column in a
-- short transaction (access is cut at once), and the purge worker erases the
-- data in bounded steps. NULL means the account is live.
-- NOTE: no CONCURRENTLY — see 022; the partial index only covers pending rows,
-- so the build is instant.
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS deletion_requested_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_accounts_deletion_requested
    ON accounts (deletion_requested_at)
    WHERE deletion_requested_at IS NOT NULL;
