-- Manual rollback for 0015_pyq.up.sql (run newest first). Drops uploaded-paper records and their extracted
-- questions; bank questions promoted from them and the original documents are kept.
DROP TABLE IF EXISTS pyq_questions;
DROP TABLE IF EXISTS pyq_papers;
DELETE FROM schema_migrations WHERE version = '0015';
