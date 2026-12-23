-- Manual rollback for 0022_learning_sharing.up.sql (run newest first). Sharing choices are lost; nothing else is touched.
DROP TABLE IF EXISTS learning_sharing;
DELETE FROM schema_migrations WHERE version = '0022';
