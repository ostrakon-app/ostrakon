-- 013_tenants.down.sql
-- Remove tenant-related tables

-- Drop partial index for tenant-owned triggers
DROP INDEX IF EXISTS idx_triggers_tenant_owner;

-- Drop the trigger
DROP TRIGGER IF EXISTS tenant_updated_at ON tenants;
DROP FUNCTION IF EXISTS update_tenant_updated_at();

-- Drop tables in reverse order of creation (to respect foreign keys)
DROP TABLE IF EXISTS tenant_invitations;
DROP TABLE IF EXISTS tenant_members;
DROP TABLE IF EXISTS tenants;

-- Drop enum type
DROP TYPE IF EXISTS tenant_role;
