-- Roll back 0013_knowledge_links first: it depends on these tables.
-- Manual rollback for 0012_knowledge_graph.up.sql. Drops all knowledge graph data.
-- It also removes the bookkeeping row so the migration can be applied again.
DROP TABLE IF EXISTS knowledge_edges;
DROP TABLE IF EXISTS knowledge_nodes;
DELETE FROM schema_migrations WHERE version = '0012';
