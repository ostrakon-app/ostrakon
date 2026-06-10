-- No CONCURRENTLY — must be transaction-safe (see the up migration).
DROP INDEX IF EXISTS idx_refresh_tokens_family;
DROP INDEX IF EXISTS idx_triggers_visibility;
DROP INDEX IF EXISTS idx_triggers_slug;
DROP INDEX IF EXISTS idx_triggers_owner;
