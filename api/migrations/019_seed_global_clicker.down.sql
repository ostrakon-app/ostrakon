-- 019_seed_global_clicker.down.sql
-- Remove the Global Clicker system trigger and system account

DELETE FROM triggers WHERE slug = 'global-clicker' AND owner_type = 'system';

-- Only delete system account if no other triggers reference it
DELETE FROM accounts
WHERE id = '00000000-0000-0000-0000-000000000000'::uuid
AND NOT EXISTS (
    SELECT 1 FROM triggers WHERE account_id = '00000000-0000-0000-0000-000000000000'::uuid
);
