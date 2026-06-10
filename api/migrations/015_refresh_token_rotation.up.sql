-- Add rotation tracking columns for refresh token security
ALTER TABLE refresh_tokens
ADD COLUMN family_id UUID NOT NULL DEFAULT gen_random_uuid(),
ADD COLUMN generation INT NOT NULL DEFAULT 0,
ADD COLUMN revoked_at TIMESTAMPTZ,
ADD COLUMN rotated_at TIMESTAMPTZ;

-- Index for family-based queries (token chain lookups)
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_family_gen ON refresh_tokens (family_id, generation);

-- Partial index for finding revoked tokens efficiently
CREATE INDEX idx_refresh_tokens_revoked ON refresh_tokens (revoked_at) WHERE revoked_at IS NOT NULL;

-- Partial index for cleanup of old rotated tokens
CREATE INDEX idx_refresh_tokens_rotated ON refresh_tokens (rotated_at) WHERE rotated_at IS NOT NULL;
