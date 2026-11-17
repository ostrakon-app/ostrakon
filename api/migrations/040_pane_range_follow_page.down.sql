-- The pre-040 ranges are lost (they were never explicit choices): panes without a
-- range get 24h, the value the builder and the default panes used.

ALTER TABLE panes DISABLE TRIGGER pane_updated_at;
UPDATE panes SET config = jsonb_set(config, '{range}', '"24h"') WHERE NOT (config ? 'range');
ALTER TABLE panes ENABLE TRIGGER pane_updated_at;
