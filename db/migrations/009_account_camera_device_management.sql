-- Phase 2: Account & Sub-account management, Truck custom name & two-phase deletion,
-- Camera dual independent controls, and Hybrid Device Provisioning.

-- 1. Users: parent/sub-account relationship & capability toggle
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS parent_user_id TEXT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS sub_account_enabled BOOLEAN NOT NULL DEFAULT FALSE;

CREATE INDEX IF NOT EXISTS users_parent_user_id_idx ON users (parent_user_id) WHERE parent_user_id IS NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'users_sub_account_rules_check'
    ) THEN
        ALTER TABLE users
            ADD CONSTRAINT users_sub_account_rules_check CHECK (
                parent_user_id IS NULL
                OR (
                    account_role = 'general_user'
                    AND sub_account_enabled = FALSE
                    AND parent_user_id <> user_id
                )
            );
    END IF;
END $$;

CREATE OR REPLACE FUNCTION enforce_sub_account_hierarchy()
RETURNS TRIGGER AS $$
DECLARE
    parent_role TEXT;
    parent_parent TEXT;
BEGIN
    IF NEW.parent_user_id IS NOT NULL THEN
        SELECT account_role, parent_user_id
        INTO parent_role, parent_parent
        FROM users
        WHERE user_id = NEW.parent_user_id;

        IF NOT FOUND OR parent_role <> 'general_user' OR parent_parent IS NOT NULL THEN
            RAISE EXCEPTION 'sub-account parent must be a top-level general_user';
        END IF;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_users_sub_account_hierarchy ON users;
CREATE TRIGGER trg_users_sub_account_hierarchy
    BEFORE INSERT OR UPDATE OF parent_user_id ON users
    FOR EACH ROW
    EXECUTE FUNCTION enforce_sub_account_hierarchy();

CREATE OR REPLACE FUNCTION enforce_user_trucks_main_account_only()
RETURNS TRIGGER AS $$
DECLARE
    target_role TEXT;
    target_parent TEXT;
BEGIN
    SELECT account_role, parent_user_id
    INTO target_role, target_parent
    FROM users
    WHERE user_id = NEW.user_id;

    IF NOT FOUND OR target_role <> 'general_user' OR target_parent IS NOT NULL THEN
        RAISE EXCEPTION 'truck authorizations may only be assigned to top-level general_user accounts';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_user_trucks_main_account_only ON user_trucks;
CREATE TRIGGER trg_user_trucks_main_account_only
    BEFORE INSERT OR UPDATE OF user_id ON user_trucks
    FOR EACH ROW
    EXECUTE FUNCTION enforce_user_trucks_main_account_only();

-- 2. Trucks: custom_name, lifecycle_state, delete_error, device_last_seen_at
ALTER TABLE trucks
    ADD COLUMN IF NOT EXISTS custom_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS lifecycle_state TEXT NOT NULL DEFAULT 'active',
    ADD COLUMN IF NOT EXISTS delete_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS device_last_seen_at TIMESTAMPTZ NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'trucks_lifecycle_state_check'
    ) THEN
        ALTER TABLE trucks
            ADD CONSTRAINT trucks_lifecycle_state_check CHECK (lifecycle_state IN ('active', 'deleting'));
    END IF;
END $$;

-- 3. Cameras: independent view-block & desired/reported stream control
ALTER TABLE cameras
    ADD COLUMN IF NOT EXISTS is_view_blocked BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS desired_stream_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS reported_stream_state TEXT NOT NULL DEFAULT 'unknown',
    ADD COLUMN IF NOT EXISTS reported_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS reported_at TIMESTAMPTZ NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'cameras_reported_stream_state_check'
    ) THEN
        ALTER TABLE cameras
            ADD CONSTRAINT cameras_reported_stream_state_check CHECK (
                reported_stream_state IN ('unknown', 'streaming', 'stopped', 'error')
            );
    END IF;
END $$;

-- 4. Device provisioning: short-lived one-time registration tokens & formal per-truck credentials
CREATE TABLE IF NOT EXISTS truck_registration_tokens (
    token_id TEXT PRIMARY KEY,
    truck_id TEXT NOT NULL REFERENCES trucks(truck_id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_by TEXT NULL REFERENCES users(user_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS truck_registration_tokens_truck_id_idx
    ON truck_registration_tokens (truck_id);

CREATE TABLE IF NOT EXISTS truck_device_credentials (
    credential_id TEXT PRIMARY KEY,
    truck_id TEXT NOT NULL REFERENCES trucks(truck_id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    revoked_at TIMESTAMPTZ NULL,
    last_used_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS truck_device_credentials_truck_id_idx
    ON truck_device_credentials (truck_id);

CREATE UNIQUE INDEX IF NOT EXISTS truck_device_credentials_active_truck_uidx
    ON truck_device_credentials (truck_id)
    WHERE revoked_at IS NULL;

-- 5. Granular sub-account truck/camera permissions (strictly bounded by parent's user_trucks)
CREATE TABLE IF NOT EXISTS sub_account_camera_permissions (
    sub_user_id TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    truck_id TEXT NOT NULL,
    camera_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (sub_user_id, truck_id, camera_id),
    FOREIGN KEY (truck_id, camera_id) REFERENCES cameras(truck_id, camera_id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS sub_account_camera_permissions_truck_idx
    ON sub_account_camera_permissions (sub_user_id, truck_id);

CREATE OR REPLACE FUNCTION enforce_sub_account_camera_permission_scope()
RETURNS TRIGGER AS $$
DECLARE
    parent_id TEXT;
BEGIN
    SELECT parent_user_id INTO parent_id FROM users WHERE user_id = NEW.sub_user_id;
    IF NOT FOUND OR parent_id IS NULL THEN
        RAISE EXCEPTION 'camera permissions may only be assigned to sub-accounts';
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM user_trucks ut WHERE ut.user_id = parent_id AND ut.truck_id = NEW.truck_id
    ) THEN
        RAISE EXCEPTION 'sub-account camera permission cannot exceed parent account truck authorization';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_sub_account_camera_permission_scope ON sub_account_camera_permissions;
CREATE TRIGGER trg_sub_account_camera_permission_scope
    BEFORE INSERT OR UPDATE ON sub_account_camera_permissions
    FOR EACH ROW
    EXECUTE FUNCTION enforce_sub_account_camera_permission_scope();
