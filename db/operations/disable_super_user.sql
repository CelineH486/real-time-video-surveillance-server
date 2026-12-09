\set ON_ERROR_STOP on
\getenv super_user_id SUPER_USER_ID

BEGIN;
SELECT set_config('app.super_user_id', :'super_user_id', TRUE);

DO $$
DECLARE
    target_id TEXT := current_setting('app.super_user_id');
    changed_count INTEGER;
BEGIN
    UPDATE users
    SET status = 'disabled',
        auth_version = auth_version + CASE WHEN status = 'active' THEN 1 ELSE 0 END
    WHERE user_id = target_id AND account_role = 'super_user';

    GET DIAGNOSTICS changed_count = ROW_COUNT;
    IF changed_count = 0 THEN
        RAISE EXCEPTION 'Super User % was not found', target_id;
    END IF;

    DELETE FROM user_api_tokens WHERE user_id = target_id;
END $$;

COMMIT;
\unset super_user_id
