-- BEC-303: optional display name an account shows to the members of its tenants
-- and to the people it invites. NULL means no name: nothing is exposed and the UI
-- falls back to the account id. Not unique. The length and charset are validated
-- in the service (domain.MaxDisplayNameLength), not here, so the limit has a
-- single source. A nullable column without default is a catalog-only change.
ALTER TABLE accounts ADD COLUMN IF NOT EXISTS display_name TEXT;
