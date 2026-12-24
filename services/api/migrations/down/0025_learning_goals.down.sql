-- Manual rollback for 0025_learning_goals.up.sql (run newest first). Goals are lost; nothing else is touched.
DROP TABLE IF EXISTS learning_goals;
DELETE FROM schema_migrations WHERE version = '0025';
