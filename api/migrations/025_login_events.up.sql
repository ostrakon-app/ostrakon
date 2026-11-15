-- Login history: the authentication audit log shown to the account owner.
-- Only events attributable to an account are recorded; an OSP that matches no
-- account cannot be attributed and is not stored. The OSP itself is never
-- stored, only the event type, outcome and request metadata.
-- No CONCURRENTLY: the table is new and empty, so index builds take no
-- meaningful lock (same reasoning as 023_panes).

CREATE TABLE IF NOT EXISTS login_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    success BOOLEAN NOT NULL,
    ip INET,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT login_events_event_type_check
        CHECK (event_type IN ('register', 'login', 'logout', 'rotate', 'revoke'))
);

CREATE INDEX IF NOT EXISTS idx_login_events_account_created ON login_events (account_id, created_at DESC);
