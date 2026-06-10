DROP INDEX IF EXISTS idx_triggers_group_id;
ALTER TABLE triggers DROP COLUMN IF EXISTS group_id;
DROP TRIGGER IF EXISTS group_updated_at ON groups;
DROP FUNCTION IF EXISTS update_group_updated_at();
DROP TABLE IF EXISTS groups;
