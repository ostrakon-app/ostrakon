-- Additional performance indices for common query patterns
-- NOTE: no CONCURRENTLY — golang-migrate runs the file as a multi-statement
-- query (implicit transaction), and CREATE INDEX CONCURRENTLY is illegal inside
-- a transaction. Tables are small, so a brief lock during build is fine.

CREATE INDEX IF NOT EXISTS idx_triggers_owner ON triggers (owner_type, owner_id);
CREATE INDEX IF NOT EXISTS idx_triggers_slug ON triggers (slug) WHERE slug IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_triggers_visibility ON triggers (visibility);
CREATE INDEX IF NOT EXISTS idx_refresh_tokens_family ON refresh_tokens (family_id);
