DROP INDEX IF EXISTS universities_location;
UPDATE universities SET source = 'seed' WHERE source = 'wikidata';
ALTER TABLE universities DROP CONSTRAINT universities_source_check;
ALTER TABLE universities ADD CONSTRAINT universities_source_check CHECK (source IN ('seed', 'student'));
ALTER TABLE universities DROP COLUMN wikidata_id;
ALTER TABLE universities DROP COLUMN state;
DELETE FROM schema_migrations WHERE version = '0023';
