-- Country -> state -> university browsing. Adds the first-level administrative division ("state") and the
-- Wikidata item id of imported rows, and allows source = 'wikidata' for rows loaded from that dataset
-- (see docs/university-data.md for provenance and limits). Existing rows are untouched.
ALTER TABLE universities ADD COLUMN state text CHECK (state IS NULL OR char_length(state) BETWEEN 1 AND 120);
ALTER TABLE universities ADD COLUMN wikidata_id text UNIQUE CHECK (wikidata_id IS NULL OR wikidata_id ~ '^Q[0-9]+$');
ALTER TABLE universities DROP CONSTRAINT universities_source_check;
ALTER TABLE universities ADD CONSTRAINT universities_source_check CHECK (source IN ('seed', 'student', 'wikidata'));
CREATE INDEX universities_location ON universities (country, state, name);
