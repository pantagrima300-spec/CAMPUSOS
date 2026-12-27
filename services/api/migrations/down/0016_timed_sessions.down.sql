ALTER TABLE practice_sessions DROP COLUMN time_limit_seconds;
DELETE FROM schema_migrations WHERE version = '0016';
