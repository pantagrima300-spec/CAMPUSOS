-- Manual rollback for 0024_university_import_key.up.sql (run newest first, before the 0023 rollback). Rows are kept.
UPDATE universities SET source = 'wikidata' WHERE source = 'open_data';
UPDATE universities SET external_id = NULL WHERE external_id !~ '^Q[0-9]+$';
ALTER TABLE universities DROP CONSTRAINT universities_source_check;
ALTER TABLE universities ADD CONSTRAINT universities_source_check CHECK (source IN ('seed', 'student', 'wikidata'));
ALTER TABLE universities DROP CONSTRAINT universities_external_id_check;
ALTER TABLE universities ADD CONSTRAINT universities_wikidata_id_check CHECK (external_id IS NULL OR external_id ~ '^Q[0-9]+$');
ALTER TABLE universities RENAME COLUMN external_id TO wikidata_id;
DELETE FROM schema_migrations WHERE version = '0024';
