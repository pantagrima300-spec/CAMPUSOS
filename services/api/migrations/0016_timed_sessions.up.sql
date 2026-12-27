ALTER TABLE practice_sessions
    ADD COLUMN time_limit_seconds integer CHECK (time_limit_seconds IS NULL OR time_limit_seconds BETWEEN 60 AND 10800);
