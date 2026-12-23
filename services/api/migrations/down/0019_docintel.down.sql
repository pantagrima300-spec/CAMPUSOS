-- Run before 0018's rollback. Documents and chunks are untouched; only derived analysis is lost.
DROP TABLE IF EXISTS document_extractions;
DROP TABLE IF EXISTS document_pages;
DROP TABLE IF EXISTS document_analyses;
DELETE FROM schema_migrations WHERE version = '0019';
