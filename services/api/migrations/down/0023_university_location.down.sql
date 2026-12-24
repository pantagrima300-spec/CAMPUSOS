-- Manual rollback for 0023_university_location.up.sql (run newest first). Imported rows are kept (other tables
-- may reference them); their source becomes 'seed' so the old constraint holds. State and Wikidata ids are lost.
DROP INDEX IF EXISTS universities_location;
UPDATE universities SET source = 'seed' WHERE source = 'wikidata';
ALTER TABLE universities DROP CONSTRAINT universities_source_check;
ALTER TABLE universities ADD CONSTRAINT universities_source_check CHECK (source IN ('seed', 'student'));
ALTER TABLE universities DROP COLUMN wikidata_id;
ALTER TABLE universities DROP COLUMN state;
DELETE FROM schema_migrations WHERE version = '0023';
