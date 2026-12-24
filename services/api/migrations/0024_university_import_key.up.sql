-- Imported universities are keyed by a stable external id from the dataset they came from (a Wikidata item id,
-- or a derived key for other open datasets), so a re-import updates rows in place. Replaces the Wikidata-only
-- column from 0023 and allows source = 'open_data'.
ALTER TABLE universities RENAME COLUMN wikidata_id TO external_id;
ALTER TABLE universities DROP CONSTRAINT universities_wikidata_id_check;
ALTER TABLE universities ADD CONSTRAINT universities_external_id_check CHECK (external_id IS NULL OR char_length(external_id) BETWEEN 1 AND 200);
ALTER TABLE universities DROP CONSTRAINT universities_source_check;
ALTER TABLE universities ADD CONSTRAINT universities_source_check CHECK (source IN ('seed', 'student', 'wikidata', 'open_data'));
