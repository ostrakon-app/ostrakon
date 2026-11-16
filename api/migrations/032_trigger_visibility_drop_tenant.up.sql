-- 032_trigger_visibility_drop_tenant.up.sql
-- Schema half of BEC-188: drop the 'tenant' value from trigger_visibility.
-- 031 must have moved every 'tenant' row to 'private' first; a leftover row
-- makes the USING cast below fail and aborts the migration instead of losing it.
--
-- PostgreSQL cannot remove an enum value, so the type is replaced: rename the
-- old one, create the new one, retype the column, drop the old type. The
-- partial indexes and the check constraint that compare visibility to the enum
-- literal cannot be retyped in place (the rebuild compares the new type with
-- the old one and fails), so they are dropped first and recreated after, with
-- the same definitions as 012, 017 and 018.
--
-- Lock: ALTER COLUMN TYPE rewrites triggers under ACCESS EXCLUSIVE. Acceptable
-- here: the table holds one row per trigger (same reasoning as 024/026/027).

DROP INDEX IF EXISTS idx_triggers_public;
DROP INDEX IF EXISTS idx_triggers_visibility_created_at;
DROP INDEX IF EXISTS idx_triggers_public_slug;
ALTER TABLE triggers DROP CONSTRAINT IF EXISTS chk_public_events_requires_public_visibility;

ALTER TABLE triggers ALTER COLUMN visibility DROP DEFAULT;

ALTER TYPE trigger_visibility RENAME TO trigger_visibility_old;
CREATE TYPE trigger_visibility AS ENUM ('private', 'public');

ALTER TABLE triggers
    ALTER COLUMN visibility TYPE trigger_visibility
    USING visibility::text::trigger_visibility;

ALTER TABLE triggers ALTER COLUMN visibility SET DEFAULT 'private';

DROP TYPE trigger_visibility_old;

CREATE INDEX idx_triggers_public ON triggers (id) WHERE visibility = 'public';
CREATE INDEX idx_triggers_visibility_created_at ON triggers (visibility, created_at DESC) WHERE visibility = 'public';
CREATE INDEX idx_triggers_public_slug ON triggers (slug) WHERE visibility = 'public' AND slug IS NOT NULL;
ALTER TABLE triggers
    ADD CONSTRAINT chk_public_events_requires_public_visibility
    CHECK (NOT allow_public_events OR visibility = 'public');
