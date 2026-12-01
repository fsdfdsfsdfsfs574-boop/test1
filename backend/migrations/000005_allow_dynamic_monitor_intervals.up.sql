ALTER TABLE monitors DROP CONSTRAINT IF EXISTS monitors_interval_seconds_check;
ALTER TABLE monitors ADD CONSTRAINT monitors_interval_seconds_check CHECK (interval_seconds BETWEEN 5 AND 86400);
