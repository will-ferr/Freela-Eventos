DROP TABLE IF EXISTS user_tokens;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS mfa;
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS ck_users_totp_enabled_has_secret,
    DROP COLUMN IF EXISTS totp_last_counter,
    DROP COLUMN IF EXISTS totp_enabled_at,
    DROP COLUMN IF EXISTS totp_secret,
    DROP COLUMN IF EXISTS email_verified_at;
