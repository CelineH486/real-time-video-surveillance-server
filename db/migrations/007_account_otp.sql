DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM schema_migrations WHERE version = '007') THEN
        RAISE EXCEPTION 'migration 007 is already recorded';
    END IF;
END $$;

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS must_change_password BOOLEAN NOT NULL DEFAULT FALSE;

CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_unique_idx
    ON users (LOWER(email));

CREATE TABLE IF NOT EXISTS user_otps (
    user_id TEXT NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    purpose TEXT NOT NULL CHECK (purpose IN ('password_change', 'forgot_password')),
    verifier TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    failed_attempts INTEGER NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, purpose)
);

CREATE TABLE IF NOT EXISTS otp_send_events (
    event_id BIGSERIAL PRIMARY KEY,
    email_normalized TEXT NOT NULL,
    client_ip INET NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS otp_send_events_email_time_idx
    ON otp_send_events (email_normalized, sent_at DESC);
CREATE INDEX IF NOT EXISTS otp_send_events_ip_time_idx
    ON otp_send_events (client_ip, sent_at DESC);

INSERT INTO schema_migrations (version) VALUES ('007')
ON CONFLICT (version) DO NOTHING;
