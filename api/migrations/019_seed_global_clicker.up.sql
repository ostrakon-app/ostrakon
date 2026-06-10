-- 019_seed_global_clicker.up.sql
-- Create system account and Global Clicker trigger

-- Create a system account (if not exists) for system-owned triggers
INSERT INTO accounts (id, passphrase_hash, passphrase_blind_index, plan, created_at)
VALUES (
    '00000000-0000-0000-0000-000000000000'::uuid,
    '$argon2id$v=19$m=65536,t=3,p=4$SYSTEM$SYSTEM_ACCOUNT_NOT_FOR_LOGIN',
    'SYSTEM_ACCOUNT_RESERVED',
    'admin',
    NOW()
) ON CONFLICT (id) DO NOTHING;

-- Create the Global Clicker system trigger
INSERT INTO triggers (
    id,
    account_id,
    owner_type,
    owner_id,
    created_by,
    name,
    slug,
    tags,
    color,
    description,
    visibility,
    allow_public_events,
    event_mode,
    max_batch_size,
    created_at,
    updated_at
) VALUES (
    gen_random_uuid(),
    '00000000-0000-0000-0000-000000000000'::uuid,
    'system',
    '00000000-0000-0000-0000-000000000000'::uuid,
    '00000000-0000-0000-0000-000000000000'::uuid,
    'Global Clicker',
    'global-clicker',
    ARRAY['global', 'counter'],
    '#3B82F6',
    'Un compteur global que tout le monde peut incrémenter',
    'public',
    true,
    'both',
    NULL,
    NOW(),
    NOW()
) ON CONFLICT DO NOTHING;
