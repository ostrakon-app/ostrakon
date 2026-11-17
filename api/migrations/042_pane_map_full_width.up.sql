-- Data migration (BEC-234): the map pane has always spanned the whole row in the
-- Overview, so existing map panes become full width and keep their look.
-- The 041 trigger leaves updated_at alone for a width-only change, so the pinned
-- order and the "last edited" dates are untouched. Tiny table, brief lock.

UPDATE panes SET width = 'full' WHERE config->>'viz' = 'map';
