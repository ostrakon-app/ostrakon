-- 031_backfill_trigger_visibility.down.sql
-- Restores the technical 'public' tag on public triggers, as the tag sync kept
-- it before BEC-188. The 'tenant' -> 'private' move is not reversible: the
-- former tenant rows are indistinguishable from other private triggers, and
-- the level carried no access of its own.

UPDATE triggers
SET tags = array_append(tags, 'public')
WHERE visibility = 'public'
  AND NOT ('public' = ANY(tags));
