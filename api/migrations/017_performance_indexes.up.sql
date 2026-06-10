-- Performance optimization indexes based on code review findings

-- Composite index for efficient public trigger listing with pagination
-- Optimizes: ListPublicFiltered(), ListPublic() queries that filter by visibility
-- and sort by created_at DESC with LIMIT/OFFSET
CREATE INDEX IF NOT EXISTS idx_triggers_visibility_created_at
ON triggers (visibility, created_at DESC)
WHERE visibility = 'public';

-- Index for tenant member queries by account
-- Optimizes: GetByAccountID() which joins tenant_members to find all tenants for an account
CREATE INDEX IF NOT EXISTS idx_tenant_members_account_tenant
ON tenant_members (account_id, tenant_id);
