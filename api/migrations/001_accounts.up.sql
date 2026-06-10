-- 001_accounts.up.sql
-- Create plan tier enum and accounts table

CREATE TYPE plan_tier AS ENUM ('free', 'premium', 'admin');

CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    passphrase_hash TEXT NOT NULL,
    plan plan_tier NOT NULL DEFAULT 'free',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_accounts_created_at ON accounts (created_at);
