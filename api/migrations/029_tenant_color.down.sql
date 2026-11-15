-- 029_tenant_color.down.sql

ALTER TABLE tenants DROP COLUMN IF EXISTS color;
