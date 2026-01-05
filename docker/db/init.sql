-- Becounted Database Initialization Script
-- This file combines all migrations for Docker initialization
-- Order: extensions -> accounts -> refresh_tokens -> triggers -> api_keys -> events

-- ============================================
-- 000: Extensions
-- ============================================
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS timescaledb;

-- ============================================
-- 001: Accounts
-- ============================================
CREATE TYPE plan_tier AS ENUM ('free', 'premium', 'admin');

CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    passphrase_hash TEXT NOT NULL,
    plan plan_tier NOT NULL DEFAULT 'free',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_accounts_created_at ON accounts (created_at);

-- ============================================
-- 002: Refresh Tokens
-- ============================================
CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_refresh_tokens_account_id ON refresh_tokens (account_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens (expires_at);

-- ============================================
-- 003: Triggers
-- ============================================
CREATE TABLE triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_triggers_account_name UNIQUE (account_id, name)
);

CREATE INDEX idx_triggers_account_id ON triggers (account_id);
CREATE INDEX idx_triggers_created_at ON triggers (created_at);

-- ============================================
-- 004: API Keys
-- ============================================
CREATE TABLE api_keys (
    id TEXT PRIMARY KEY,
    account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    key_hash TEXT NOT NULL,
    name TEXT,
    scopes TEXT[] NOT NULL DEFAULT '{}',
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_api_keys_account_id ON api_keys (account_id);
CREATE INDEX idx_api_keys_key_hash ON api_keys (key_hash);

-- ============================================
-- 005: Events (TimescaleDB Hypertable)
-- ============================================
CREATE TABLE events (
    time TIMESTAMPTZ NOT NULL,
    trigger_id UUID NOT NULL REFERENCES triggers(id) ON DELETE CASCADE,
    metadata JSONB NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ NOT NULL
);

-- Transform to TimescaleDB hypertable
SELECT create_hypertable('events', 'time', if_not_exists => TRUE);

-- Index for metadata queries (GIN for JSONB containment)
CREATE INDEX idx_events_metadata ON events USING GIN (metadata);

-- Index for trigger lookups
CREATE INDEX idx_events_trigger_id ON events (trigger_id, time DESC);

-- Index for retention cleanup job
CREATE INDEX idx_events_expires_at ON events (expires_at);
