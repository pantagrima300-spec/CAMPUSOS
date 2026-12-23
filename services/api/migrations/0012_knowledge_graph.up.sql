-- Phase 1 (evolution): personal academic knowledge graph. Private to each student.
-- Nodes are units, topics, subtopics and concepts. Edges relate them. Every node and edge records where it
-- came from (extracted by a parser or made by the student), a heuristic confidence, and a review status, so
-- machine suggestions are never mistaken for something the student confirmed.
--
-- Rollback: down/0012_knowledge_graph.down.sql (manual; the migrator only applies *.up.sql).

CREATE TABLE knowledge_nodes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id uuid NOT NULL,
    topic_id   uuid,                       -- optional link to a planner topic
    kind       text NOT NULL CHECK (kind IN ('unit', 'topic', 'subtopic', 'concept')),
    title      text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    origin     text NOT NULL CHECK (origin IN ('student', 'extracted')),
    method     text CHECK (method IS NULL OR char_length(method) BETWEEN 1 AND 60),   -- e.g. "syllabus_import:heading"
    confidence real CHECK (confidence IS NULL OR confidence BETWEEN 0 AND 1),        -- uncalibrated heuristic, not a probability
    status     text NOT NULL CHECK (status IN ('suggested', 'confirmed', 'rejected')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (topic_id, user_id) REFERENCES topics (id, user_id) ON DELETE SET NULL (topic_id),
    CHECK (origin = 'extracted' OR status <> 'suggested')   -- only machine output can be merely suggested
);
CREATE UNIQUE INDEX knowledge_nodes_title ON knowledge_nodes (user_id, subject_id, kind, lower(title));
CREATE INDEX knowledge_nodes_subject ON knowledge_nodes (user_id, subject_id);
CREATE INDEX knowledge_nodes_topic ON knowledge_nodes (topic_id) WHERE topic_id IS NOT NULL;

CREATE TABLE knowledge_edges (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    from_id    uuid NOT NULL,
    to_id      uuid NOT NULL,
    -- CONTAINS: from is the parent of to.  REQUIRES: from needs to understood first.
    -- FOLLOWS: from comes after to in the syllabus.  RELATED_TO: symmetric, stored once.
    kind       text NOT NULL CHECK (kind IN ('CONTAINS', 'REQUIRES', 'RELATED_TO', 'FOLLOWS')),
    origin     text NOT NULL CHECK (origin IN ('student', 'extracted')),
    method     text CHECK (method IS NULL OR char_length(method) BETWEEN 1 AND 60),
    confidence real CHECK (confidence IS NULL OR confidence BETWEEN 0 AND 1),
    status     text NOT NULL CHECK (status IN ('suggested', 'confirmed', 'rejected')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, from_id, to_id, kind),
    FOREIGN KEY (from_id, user_id) REFERENCES knowledge_nodes (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (to_id, user_id) REFERENCES knowledge_nodes (id, user_id) ON DELETE CASCADE,
    CHECK (from_id <> to_id),
    CHECK (origin = 'extracted' OR status <> 'suggested')
);
CREATE INDEX knowledge_edges_from ON knowledge_edges (user_id, from_id, kind);
CREATE INDEX knowledge_edges_to ON knowledge_edges (user_id, to_id, kind);

CREATE TRIGGER knowledge_nodes_updated BEFORE UPDATE ON knowledge_nodes FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER knowledge_edges_updated BEFORE UPDATE ON knowledge_edges FOR EACH ROW EXECUTE FUNCTION set_updated_at();
