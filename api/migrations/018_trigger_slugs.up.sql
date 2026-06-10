-- 018_trigger_slugs.up.sql
-- Add slug field to triggers for URL-friendly public access

-- Add slug column (nullable for existing triggers)
ALTER TABLE triggers ADD COLUMN IF NOT EXISTS slug TEXT;

-- Add 'system' to owner_type enum if it doesn't exist
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_enum WHERE enumlabel = 'system' AND enumtypid = 'owner_type'::regtype) THEN
        ALTER TYPE owner_type ADD VALUE IF NOT EXISTS 'system';
    END IF;
EXCEPTION
    WHEN undefined_object THEN
        -- owner_type might be TEXT, not enum - that's fine
        NULL;
END $$;

-- Simple unique index on slug (globally unique slugs for simplicity)
-- This ensures no two triggers can have the same slug
CREATE UNIQUE INDEX IF NOT EXISTS idx_triggers_slug_unique
ON triggers (slug)
WHERE slug IS NOT NULL;

-- Index for fast slug lookups on public triggers
CREATE INDEX IF NOT EXISTS idx_triggers_public_slug
ON triggers (slug)
WHERE visibility = 'public' AND slug IS NOT NULL;
