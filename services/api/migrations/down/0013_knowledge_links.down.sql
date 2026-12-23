-- Manual rollback for 0013_knowledge_links.up.sql. Removes the links only; documents and questions stay.
DROP TABLE IF EXISTS knowledge_links;
DELETE FROM schema_migrations WHERE version = '0013';
