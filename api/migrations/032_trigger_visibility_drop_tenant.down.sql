-- 032_trigger_visibility_drop_tenant.down.sql
-- Recreates the three-value enum. No row uses 'tenant' after the up migration,
-- so the retype is a plain cast.

DROP INDEX IF EXISTS idx_triggers_public;
DROP INDEX IF EXISTS idx_triggers_visibility_created_at;
DROP INDEX IF EXISTS idx_triggers_public_slug;
ALTER TABLE triggers DROP CONSTRAINT IF EXISTS chk_public_events_requires_public_visibility;

ALTER TABLE triggers ALTER COLUMN visibility DROP DEFAULT;

ALTER TYPE trigger_visibility RENAME TO trigger_visibility_new;
CREATE TYPE trigger_visibility AS ENUM ('private', 'tenant', 'public');

ALTER TABLE triggers
    ALTER COLUMN visibility TYPE trigger_visibility
    USING visibility::text::trigger_visibility;

ALTER TABLE triggers ALTER COLUMN visibility SET DEFAULT 'private';

DROP TYPE trigger_visibility_new;

CREATE INDEX idx_triggers_public ON triggers (id) WHERE visibility = 'public';
CREATE INDEX idx_triggers_visibility_created_at ON triggers (visibility, created_at DESC) WHERE visibility = 'public';
CREATE INDEX idx_triggers_public_slug ON triggers (slug) WHERE visibility = 'public' AND slug IS NOT NULL;
ALTER TABLE triggers
    ADD CONSTRAINT chk_public_events_requires_public_visibility
    CHECK (NOT allow_public_events OR visibility = 'public');
