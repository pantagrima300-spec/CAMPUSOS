ALTER TABLE universities RENAME COLUMN wikidata_id TO external_id;
ALTER TABLE universities DROP CONSTRAINT universities_wikidata_id_check;
ALTER TABLE universities ADD CONSTRAINT universities_external_id_check CHECK (external_id IS NULL OR char_length(external_id) BETWEEN 1 AND 200);
ALTER TABLE universities DROP CONSTRAINT universities_source_check;
ALTER TABLE universities ADD CONSTRAINT universities_source_check CHECK (source IN ('seed', 'student', 'wikidata', 'open_data'));
