DROP TABLE IF EXISTS diagnosis_feedback;
ALTER TABLE question_attempts DROP CONSTRAINT IF EXISTS question_attempts_id_user;
DELETE FROM schema_migrations WHERE version = '0020';
