-- Evolution Phase 2 (slice C): timed practice sessions.
-- A timed session has a limit in seconds, counted from created_at. The deadline is decided by the
-- SERVER clock, so answers after it (plus a short grace for network delay) are refused whatever the
-- browser says. The per-answer "seconds" the client reports stay unverified.
ALTER TABLE practice_sessions
    ADD COLUMN time_limit_seconds integer CHECK (time_limit_seconds IS NULL OR time_limit_seconds BETWEEN 60 AND 10800);
