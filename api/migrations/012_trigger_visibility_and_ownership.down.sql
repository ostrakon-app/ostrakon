-- 012_trigger_visibility_and_ownership.down.sql
-- Rollback visibility enum and ownership polymorphism from triggers

-- Drop the updated_at trigger
DROP TRIGGER IF EXISTS trigger_updated_at ON triggers;
DROP FUNCTION IF EXISTS update_trigger_updated_at();

-- Restore the old unique constraint
ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS uq_triggers_owner_name;

ALTER TABLE triggers
ADD CONSTRAINT uq_triggers_account_name UNIQUE (account_id, name);

-- Drop the new constraint
ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS chk_public_events_requires_public_visibility;

-- Restore public tag index
CREATE INDEX IF NOT EXISTS idx_triggers_public_tag ON triggers USING GIN (tags) WHERE 'public' = ANY(tags);

-- Restore the public tag for triggers with public visibility
UPDATE triggers
SET tags = array_append(tags, 'public')
WHERE visibility = 'public'
AND NOT ('public' = ANY(tags));

-- Drop new indexes
DROP INDEX IF EXISTS idx_triggers_public;
DROP INDEX IF EXISTS idx_triggers_visibility;
DROP INDEX IF EXISTS idx_triggers_owner;

-- Drop foreign key
ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS fk_triggers_created_by;

-- Drop new columns
ALTER TABLE triggers
DROP COLUMN IF EXISTS updated_at,
DROP COLUMN IF EXISTS created_by,
DROP COLUMN IF EXISTS owner_id,
DROP COLUMN IF EXISTS owner_type,
DROP COLUMN IF EXISTS visibility;

-- Drop enum types
DROP TYPE IF EXISTS owner_type;
DROP TYPE IF EXISTS trigger_visibility;
