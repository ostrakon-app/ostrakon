-- 029_tenant_color.up.sql
-- Display colour of a tenant, shown by the organizations list and detail pages.
-- NOT NULL with an empty default rather than nullable: an empty string already
-- means "no colour chosen", so readers never have to handle NULL and the web
-- falls back to a theme token.
-- No CONCURRENTLY: adding a column with a constant default is metadata-only on
-- PostgreSQL 11+, and tenants holds one row per organization (same reasoning as
-- 024/026).

ALTER TABLE tenants ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT '';
