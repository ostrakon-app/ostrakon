-- Add enterprise plan tier to plan_tier enum
-- This extends the existing enum to include 'enterprise' between 'premium' and 'admin'

ALTER TYPE plan_tier ADD VALUE IF NOT EXISTS 'enterprise' AFTER 'premium';
