-- 013_tenants.up.sql
-- Create tenant-related tables

-- Create tenant role enum
DO $$ BEGIN
    CREATE TYPE tenant_role AS ENUM ('owner', 'admin', 'member', 'viewer');
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- Create tenants table
CREATE TABLE IF NOT EXISTS tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    description TEXT,
    owner_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    plan VARCHAR(20) NOT NULL DEFAULT 'free',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create indexes for tenants
CREATE INDEX IF NOT EXISTS idx_tenants_owner_id ON tenants (owner_id);
CREATE INDEX IF NOT EXISTS idx_tenants_slug ON tenants (slug);
CREATE INDEX IF NOT EXISTS idx_tenants_created_at ON tenants (created_at);

-- Create tenant_members table
CREATE TABLE IF NOT EXISTS tenant_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    role tenant_role NOT NULL DEFAULT 'member',
    invited_by UUID REFERENCES accounts(id) ON DELETE SET NULL,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Each account can only be a member once per tenant
    CONSTRAINT uq_tenant_member UNIQUE (tenant_id, account_id)
);

-- Create indexes for tenant_members
CREATE INDEX IF NOT EXISTS idx_tenant_members_tenant_id ON tenant_members (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_members_account_id ON tenant_members (account_id);
CREATE INDEX IF NOT EXISTS idx_tenant_members_role ON tenant_members (role);

-- Create tenant_invitations table
CREATE TABLE IF NOT EXISTS tenant_invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    role tenant_role NOT NULL DEFAULT 'member',
    created_by UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_by UUID REFERENCES accounts(id) ON DELETE SET NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Create indexes for tenant_invitations
CREATE INDEX IF NOT EXISTS idx_tenant_invitations_tenant_id ON tenant_invitations (tenant_id);
CREATE INDEX IF NOT EXISTS idx_tenant_invitations_token ON tenant_invitations (token);
CREATE INDEX IF NOT EXISTS idx_tenant_invitations_expires_at ON tenant_invitations (expires_at);

-- Add trigger to update updated_at on tenants
CREATE OR REPLACE FUNCTION update_tenant_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS tenant_updated_at ON tenants;
CREATE TRIGGER tenant_updated_at
    BEFORE UPDATE ON tenants
    FOR EACH ROW
    EXECUTE FUNCTION update_tenant_updated_at();

-- Add foreign key constraint for trigger owner_id referencing tenants
-- This allows triggers to be owned by tenants (when owner_type = 'tenant')
-- Note: We cannot add a strict FK because owner_id can reference either accounts or tenants
-- The application layer will enforce referential integrity based on owner_type

-- Create a partial index for tenant-owned triggers
CREATE INDEX IF NOT EXISTS idx_triggers_tenant_owner ON triggers (owner_id) WHERE owner_type = 'tenant';
