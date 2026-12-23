-- Manual rollback for 0021_coding_diagnosis.up.sql (run newest first). Submissions are untouched; feedback is lost.
DROP TABLE IF EXISTS coding_diagnosis_feedback;
DELETE FROM schema_migrations WHERE version = '0021';
