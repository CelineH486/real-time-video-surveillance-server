CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM schema_migrations WHERE version = '006') THEN
        RAISE EXCEPTION 'migration 006 is already recorded';
    END IF;
END $$;

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS account_role TEXT NOT NULL DEFAULT 'general_user';

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS auth_version BIGINT NOT NULL DEFAULT 1;

UPDATE users SET account_role = 'general_user' WHERE account_role IS NULL;
UPDATE users SET auth_version = 1 WHERE auth_version IS NULL;

ALTER TABLE users ALTER COLUMN account_role SET DEFAULT 'general_user';
ALTER TABLE users ALTER COLUMN account_role SET NOT NULL;
ALTER TABLE users ALTER COLUMN auth_version SET DEFAULT 1;
ALTER TABLE users ALTER COLUMN auth_version SET NOT NULL;

ALTER TABLE trucks
    ADD COLUMN IF NOT EXISTS is_enabled BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE trucks
    ADD COLUMN IF NOT EXISTS auth_version BIGINT NOT NULL DEFAULT 1;

UPDATE trucks SET is_enabled = TRUE WHERE is_enabled IS NULL;
UPDATE trucks SET auth_version = 1 WHERE auth_version IS NULL;

ALTER TABLE trucks ALTER COLUMN is_enabled SET DEFAULT TRUE;
ALTER TABLE trucks ALTER COLUMN is_enabled SET NOT NULL;
ALTER TABLE trucks ALTER COLUMN auth_version SET DEFAULT 1;
ALTER TABLE trucks ALTER COLUMN auth_version SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'users_account_role_check'
          AND conrelid = 'users'::regclass
    ) THEN
        ALTER TABLE users
            ADD CONSTRAINT users_account_role_check
            CHECK (account_role IN ('super_user', 'general_user'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'users_auth_version_check'
          AND conrelid = 'users'::regclass
    ) THEN
        ALTER TABLE users
            ADD CONSTRAINT users_auth_version_check
            CHECK (auth_version >= 1);
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'trucks_auth_version_check'
          AND conrelid = 'trucks'::regclass
    ) THEN
        ALTER TABLE trucks
            ADD CONSTRAINT trucks_auth_version_check
            CHECK (auth_version >= 1);
    END IF;
END $$;

INSERT INTO schema_migrations (version)
VALUES ('000'), ('001'), ('002'), ('003'), ('004'), ('005'), ('006')
ON CONFLICT (version) DO NOTHING;
