-- Add blind index for O(1) OSP lookup while maintaining security
-- The blind index is SHA256(osp), enabling fast lookups before Argon2 verification
ALTER TABLE accounts
ADD COLUMN passphrase_blind_index VARCHAR(64);

-- Create unique index for fast lookups
-- UNIQUE also prevents duplicate OSPs (which would be a security issue)
CREATE UNIQUE INDEX idx_accounts_blind_index ON accounts (passphrase_blind_index)
WHERE passphrase_blind_index IS NOT NULL;

-- Note: Existing accounts will have NULL blind_index until they rotate their OSP
-- This is acceptable as the system falls back to full scan for legacy accounts