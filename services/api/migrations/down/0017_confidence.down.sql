-- Manual rollback for 0017_confidence.up.sql (run newest first). Drops the confidence ratings; attempts are kept.
ALTER TABLE question_attempts DROP COLUMN confidence;
DELETE FROM schema_migrations WHERE version = '0017';
