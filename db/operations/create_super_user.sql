\set ON_ERROR_STOP on
\getenv super_user_email SUPER_USER_EMAIL
\getenv super_user_display_name SUPER_USER_DISPLAY_NAME
\getenv super_user_password SUPER_USER_PASSWORD

INSERT INTO users (
    user_id,
    email,
    display_name,
    password_hash,
    status,
    account_role,
    auth_version
)
VALUES (
    gen_random_uuid()::TEXT,
    :'super_user_email',
    :'super_user_display_name',
    crypt(:'super_user_password', gen_salt('bf', 12)),
    'active',
    'super_user',
    1
);

\unset super_user_password
