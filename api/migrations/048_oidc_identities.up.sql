-- OST-395: OIDC login. Adds the issuer and a per-account provider key to
-- auth_identities, and metadata plus the four oidc_* event types to login_events.
-- NOTE: no CONCURRENTLY (migrations run inside a transaction; see 022/033).

ALTER TABLE auth_identities ADD COLUMN IF NOT EXISTS issuer TEXT NOT NULL DEFAULT '';
ALTER TABLE auth_identities ALTER COLUMN issuer DROP DEFAULT;
ALTER TABLE auth_identities ADD CONSTRAINT auth_identities_account_provider_key
    UNIQUE (account_id, provider);

ALTER TABLE login_events ADD COLUMN IF NOT EXISTS metadata JSONB;
ALTER TABLE login_events DROP CONSTRAINT IF EXISTS login_events_event_type_check;
ALTER TABLE login_events ADD CONSTRAINT login_events_event_type_check
    CHECK (event_type IN ('register', 'login', 'logout', 'rotate', 'password_change', 'revoke',
                          'oidc_login', 'oidc_signup', 'oidc_link', 'oidc_unlink'));
