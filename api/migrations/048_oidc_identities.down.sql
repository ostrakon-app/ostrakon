-- Irreversible: the delete below drops every oidc_* login event, the up migration cannot restore them.
DELETE FROM login_events WHERE event_type IN ('oidc_login', 'oidc_signup', 'oidc_link', 'oidc_unlink');
ALTER TABLE login_events DROP CONSTRAINT IF EXISTS login_events_event_type_check;
ALTER TABLE login_events ADD CONSTRAINT login_events_event_type_check
    CHECK (event_type IN ('register', 'login', 'logout', 'rotate', 'password_change', 'revoke'));
ALTER TABLE login_events DROP COLUMN IF EXISTS metadata;
ALTER TABLE auth_identities DROP CONSTRAINT IF EXISTS auth_identities_account_provider_key;
ALTER TABLE auth_identities DROP COLUMN IF EXISTS issuer;
