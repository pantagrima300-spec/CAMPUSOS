-- Loses the stored original files and the OCR usage log. Documents, their text and chunks are untouched,
-- but text that came from OCR stays as plain stored text with no record of its source.
DROP TABLE IF EXISTS document_ocr_runs;
ALTER TABLE documents DROP COLUMN IF EXISTS needs_ocr, DROP COLUMN IF EXISTS text_source;
DROP TABLE IF EXISTS document_originals;
DELETE FROM schema_migrations WHERE version = '0026';
