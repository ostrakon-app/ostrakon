-- WARNING: PostgreSQL does not support removing values from an enum type directly
-- To rollback, you would need to:
-- 1. Update any accounts with 'enterprise' plan to 'premium' or another valid plan
-- 2. Recreate the enum type without 'enterprise'
-- 3. Alter the column to use the new type

-- For safety, this migration does not perform the rollback automatically
-- If you need to rollback, run this manually:
-- UPDATE accounts SET plan = 'premium' WHERE plan = 'enterprise';
-- UPDATE tenants SET plan = 'premium' WHERE plan = 'enterprise';

-- Note: Full rollback requires recreating the enum, which is complex and may fail if data exists
-- See: https://www.postgresql.org/docs/current/sql-altertype.html

SELECT 'Enterprise plan tier cannot be removed automatically - see migration file for instructions' AS warning;
