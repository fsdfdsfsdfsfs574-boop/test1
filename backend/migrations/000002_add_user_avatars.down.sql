ALTER TABLE users
    DROP COLUMN IF EXISTS avatar_updated_at,
    DROP COLUMN IF EXISTS avatar_mime_type,
    DROP COLUMN IF EXISTS avatar_data;
