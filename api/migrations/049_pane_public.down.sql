-- Drops the opt-in flag: every pane goes back to private by construction.
ALTER TABLE panes DROP COLUMN IF EXISTS public;
