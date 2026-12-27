CREATE TABLE assistant_consent (
    user_id      uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    consented_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE documents (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id      uuid,
    title           text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    filename        text NOT NULL CHECK (char_length(filename) <= 255),
    mime_type       text NOT NULL CHECK (mime_type IN ('text/plain', 'text/markdown', 'application/pdf')),
    size_bytes      integer NOT NULL CHECK (size_bytes >= 0),
    page_count      integer NOT NULL DEFAULT 0,
    chunk_count     integer NOT NULL DEFAULT 0,
    extracted_text  text NOT NULL DEFAULT '',
    embedding_model text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE SET NULL (subject_id)
);
CREATE INDEX documents_user ON documents (user_id, created_at DESC);

CREATE TABLE document_chunks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id uuid NOT NULL,
    user_id     uuid NOT NULL,
    chunk_index integer NOT NULL,
    page_number integer,
    content     text NOT NULL CHECK (char_length(content) BETWEEN 1 AND 4000),
    tsv         tsvector GENERATED ALWAYS AS (to_tsvector('english', content)) STORED,
    embedding   vector,
    UNIQUE (document_id, chunk_index),
    UNIQUE (id, user_id),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);
CREATE INDEX chunks_user_doc ON document_chunks (user_id, document_id, chunk_index);
CREATE INDEX chunks_tsv ON document_chunks USING gin (tsv);

CREATE TABLE assistant_conversations (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title      text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);
CREATE INDEX conversations_user ON assistant_conversations (user_id, updated_at DESC);

CREATE TABLE assistant_messages (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id uuid NOT NULL,
    user_id         uuid NOT NULL,
    role            text NOT NULL CHECK (role IN ('user', 'assistant')),
    content         text NOT NULL CHECK (char_length(content) BETWEEN 1 AND 20000),
    mode            text NOT NULL DEFAULT 'ask' CHECK (mode IN ('ask', 'explain', 'hint', 'quiz', 'summarise')),
    basis           text CHECK (basis IN ('grounded', 'general', 'insufficient')),
    model           text,
    input_tokens    integer,
    output_tokens   integer,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (conversation_id, user_id) REFERENCES assistant_conversations (id, user_id) ON DELETE CASCADE
);
CREATE INDEX messages_conversation ON assistant_messages (conversation_id, created_at);
CREATE INDEX messages_user_day ON assistant_messages (user_id, created_at) WHERE role = 'user';

CREATE TABLE assistant_message_sources (
    message_id uuid NOT NULL,
    user_id    uuid NOT NULL,
    chunk_id   uuid NOT NULL,
    ref        integer NOT NULL,
    score      real NOT NULL,
    PRIMARY KEY (message_id, ref),
    FOREIGN KEY (message_id, user_id) REFERENCES assistant_messages (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (chunk_id, user_id) REFERENCES document_chunks (id, user_id) ON DELETE CASCADE
);
