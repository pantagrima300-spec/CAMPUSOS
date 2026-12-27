ALTER TABLE question_attempts DROP COLUMN confidence;
DELETE FROM schema_migrations WHERE version = '0017';
