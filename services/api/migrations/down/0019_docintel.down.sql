DROP TABLE IF EXISTS document_extractions;
DROP TABLE IF EXISTS document_pages;
DROP TABLE IF EXISTS document_analyses;
DELETE FROM schema_migrations WHERE version = '0019';
