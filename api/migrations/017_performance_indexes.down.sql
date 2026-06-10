-- Rollback performance optimization indexes

DROP INDEX IF EXISTS idx_triggers_visibility_created_at;
DROP INDEX IF EXISTS idx_tenant_members_account_tenant;
