-- Manual rollback for 0016_timed_sessions.up.sql (run newest first). Sessions become untimed; no rows are deleted.
ALTER TABLE practice_sessions DROP COLUMN time_limit_seconds;
DELETE FROM schema_migrations WHERE version = '0016';
