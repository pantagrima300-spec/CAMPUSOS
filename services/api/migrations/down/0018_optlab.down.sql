-- Manual rollback for 0018_optlab.up.sql (run newest first). Deletes every stored experiment.
DROP TABLE optlab_experiments;
DELETE FROM schema_migrations WHERE version = '0018';
