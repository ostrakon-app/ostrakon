-- 012_trigger_visibility_and_ownership.up.sql
-- Add visibility enum and ownership polymorphism to triggers

-- Create visibility enum type
DO $$ BEGIN
    CREATE TYPE trigger_visibility AS ENUM ('private', 'tenant', 'public');
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- Create owner type enum
DO $$ BEGIN
    CREATE TYPE owner_type AS ENUM ('account', 'tenant');
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- Add new columns to triggers table
ALTER TABLE triggers
ADD COLUMN IF NOT EXISTS visibility trigger_visibility NOT NULL DEFAULT 'private',
ADD COLUMN IF NOT EXISTS owner_type owner_type NOT NULL DEFAULT 'account',
ADD COLUMN IF NOT EXISTS owner_id UUID,
ADD COLUMN IF NOT EXISTS created_by UUID,
ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

-- Migrate existing data: set owner_id and created_by from account_id for existing triggers
UPDATE triggers
SET owner_id = account_id,
    created_by = account_id
WHERE owner_id IS NULL;

-- Migrate public tag to visibility: triggers with 'public' tag become public visibility
UPDATE triggers
SET visibility = 'public'
WHERE 'public' = ANY(tags);

-- Make owner_id NOT NULL after data migration
ALTER TABLE triggers
ALTER COLUMN owner_id SET NOT NULL;

-- Add foreign key for created_by (references accounts)
ALTER TABLE triggers
ADD CONSTRAINT fk_triggers_created_by FOREIGN KEY (created_by) REFERENCES accounts(id) ON DELETE SET NULL;

-- Note: owner_id cannot have a foreign key since it can reference either accounts or tenants (tenants table doesn't exist yet)
-- We'll add this constraint in the tenant migration

-- Create index for owner lookups
CREATE INDEX IF NOT EXISTS idx_triggers_owner ON triggers (owner_type, owner_id);

-- Create index for visibility
CREATE INDEX IF NOT EXISTS idx_triggers_visibility ON triggers (visibility);

-- Create partial index for public triggers (more efficient than the old tag-based index)
CREATE INDEX IF NOT EXISTS idx_triggers_public ON triggers (id) WHERE visibility = 'public';

-- Drop the old tag-based public index if it exists
DROP INDEX IF EXISTS idx_triggers_public_tag;

-- Update constraint for allow_public_events (can only be true if visibility is public)
ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS chk_public_events_requires_public;

ALTER TABLE triggers
ADD CONSTRAINT chk_public_events_requires_public_visibility
CHECK (NOT allow_public_events OR visibility = 'public');

-- Update the unique constraint to use owner_id instead of account_id
-- First, we need to drop the old constraint
ALTER TABLE triggers
DROP CONSTRAINT IF EXISTS uq_triggers_account_name;

-- Create new unique constraint: (owner_type, owner_id, name)
ALTER TABLE triggers
ADD CONSTRAINT uq_triggers_owner_name UNIQUE (owner_type, owner_id, name);

-- Add trigger to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_trigger_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trigger_updated_at ON triggers;
CREATE TRIGGER trigger_updated_at
    BEFORE UPDATE ON triggers
    FOR EACH ROW
    EXECUTE FUNCTION update_trigger_updated_at();
