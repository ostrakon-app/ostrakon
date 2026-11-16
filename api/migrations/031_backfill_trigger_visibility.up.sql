-- 031_backfill_trigger_visibility.up.sql
-- Data half of BEC-188: trigger visibility becomes a two-level model driven by
-- the explicit visibility column (private | public). The schema half (dropping
-- the 'tenant' enum value) is 032 and needs this file to have run first.
--
-- 1. 'tenant' -> 'private'. The level never opened anything on its own: access
--    for tenant-owned triggers comes from ownership and tenant roles, and the
--    public queries only look at visibility = 'public'. Nothing becomes more or
--    less visible.
--
-- 2. The 'public' tag stops carrying a meaning. It used to be a hidden technical
--    marker kept in sync with visibility = 'public'; it is now an ordinary tag,
--    so the technical one is removed from every row (a leftover "public" tag on
--    a private trigger would read as a lie in the UI).
--
-- Triggers that carry the 'public' tag but are not visibility = 'public' were
-- never public, so they are NOT promoted: they are counted and logged, then lose
-- the tag like the others.
--
-- Counts, for the record (also raised as NOTICE below):
--   SELECT count(*) FROM triggers WHERE visibility = 'tenant';
--   SELECT count(*) FROM triggers WHERE 'public' = ANY(tags) AND visibility <> 'public';
--   SELECT count(*) FROM triggers WHERE 'public' = ANY(tags) AND visibility = 'public';
--
-- Idempotent: a second run finds no 'tenant' row and no 'public' tag.

DO $$
DECLARE
    tenant_rows     BIGINT;
    stale_tag_rows  BIGINT;
    public_tag_rows BIGINT;
BEGIN
    SELECT count(*) INTO tenant_rows FROM triggers WHERE visibility = 'tenant';
    SELECT count(*) INTO stale_tag_rows FROM triggers
        WHERE 'public' = ANY(tags) AND visibility <> 'public';
    SELECT count(*) INTO public_tag_rows FROM triggers
        WHERE 'public' = ANY(tags) AND visibility = 'public';

    RAISE NOTICE '031: % trigger(s) tenant -> private', tenant_rows;
    RAISE NOTICE '031: % trigger(s) carry the public tag without being public (left private)', stale_tag_rows;
    RAISE NOTICE '031: % public trigger(s) lose their technical public tag', public_tag_rows;
END $$;

UPDATE triggers
SET visibility = 'private'
WHERE visibility = 'tenant';

UPDATE triggers
SET tags = array_remove(tags, 'public')
WHERE 'public' = ANY(tags);
