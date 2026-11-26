-- 007_remove_user_profile_fields.sql
DROP INDEX IF EXISTS users_verified_email_idx;
DROP INDEX IF EXISTS idx_users_identity;

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS uq_users_email,
    DROP COLUMN IF EXISTS email,
    DROP COLUMN IF EXISTS email_verified,
    DROP COLUMN IF EXISTS full_name,
    DROP COLUMN IF EXISTS avatar_url,
    DROP COLUMN IF EXISTS last_login_at;
