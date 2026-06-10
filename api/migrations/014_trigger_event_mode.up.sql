-- 014_trigger_event_mode.up.sql
-- Add event_mode and max_batch_size to triggers

-- Create event_mode enum type
DO $$ BEGIN
    CREATE TYPE event_mode AS ENUM ('click', 'batch', 'both');
EXCEPTION
    WHEN duplicate_object THEN NULL;
END $$;

-- Add new columns to triggers table
ALTER TABLE triggers
ADD COLUMN IF NOT EXISTS event_mode event_mode NOT NULL DEFAULT 'both',
ADD COLUMN IF NOT EXISTS max_batch_size INTEGER;

-- Add constraint: max_batch_size must be positive if set
ALTER TABLE triggers
ADD CONSTRAINT chk_max_batch_size_positive
CHECK (max_batch_size IS NULL OR max_batch_size > 0);

-- Add constraint: max_batch_size cannot exceed global limit (100)
ALTER TABLE triggers
ADD CONSTRAINT chk_max_batch_size_limit
CHECK (max_batch_size IS NULL OR max_batch_size <= 100);

-- Create index for event_mode (useful for filtering)
CREATE INDEX IF NOT EXISTS idx_triggers_event_mode ON triggers (event_mode);

-- Comments for documentation
COMMENT ON COLUMN triggers.event_mode IS 'Controls what type of events the trigger accepts: click (individual only), batch (both), both (both)';
COMMENT ON COLUMN triggers.max_batch_size IS 'Custom batch size limit for this trigger (NULL = use global limit of 100)';
