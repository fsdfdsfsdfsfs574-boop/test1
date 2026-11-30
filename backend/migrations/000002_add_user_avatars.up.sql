ALTER TABLE users
    ADD COLUMN avatar_data BYTEA,
    ADD COLUMN avatar_mime_type TEXT,
    ADD COLUMN avatar_updated_at TIMESTAMPTZ;
