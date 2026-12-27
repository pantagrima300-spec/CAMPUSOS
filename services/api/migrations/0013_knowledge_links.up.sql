CREATE TABLE knowledge_links (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    node_id     uuid NOT NULL,
    document_id uuid,
    question_id uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (node_id, user_id) REFERENCES knowledge_nodes (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE CASCADE,
    CHECK (num_nonnulls(document_id, question_id) = 1)
);
CREATE UNIQUE INDEX knowledge_links_doc ON knowledge_links (node_id, document_id) WHERE document_id IS NOT NULL;
CREATE UNIQUE INDEX knowledge_links_question ON knowledge_links (node_id, question_id) WHERE question_id IS NOT NULL;
CREATE INDEX knowledge_links_node ON knowledge_links (user_id, node_id);
