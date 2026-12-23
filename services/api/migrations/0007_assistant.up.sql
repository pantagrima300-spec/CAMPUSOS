-- Phase 5: AI Study Assistant (RAG over the student's own documents).
-- Everything here is private to one student: every table carries user_id and children reference
-- their parent through (id, user_id) composite keys, as in Phases 2 and 3.

-- Explicit, revocable consent before any text leaves the platform for an AI provider.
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
    -- Processing is synchronous inside the upload request: a document either exists fully chunked or
    -- the upload is rejected, so there is no status column. Move to a job queue if files get large.
    -- The extracted text (pages joined by form feed) is kept so a document can be re-chunked and
    -- re-embedded ("reprocess") without keeping the original file. The original upload is NOT stored.
    extracted_text  text NOT NULL DEFAULT '',
    embedding_model text,            -- null when chunks have no vectors (keyword retrieval only)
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
    page_number integer,             -- null when the format has no pages
    content     text NOT NULL CHECK (char_length(content) BETWEEN 1 AND 4000),
    tsv         tsvector GENERATED ALWAYS AS (to_tsvector('english', content)) STORED,
    -- Untyped dimension on purpose: the provider (and so the dimension) is configurable. Searches
    -- filter by model and vector_dims, and always by user_id first, so a sequential scan of one
    -- student's chunks is small. An ANN index (HNSW) needs a fixed dimension: see docs.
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
    -- For assistant messages: 'grounded' = answered from cited document excerpts,
    -- 'general' = answered from the model's own knowledge (the student allowed it, and it is labelled),
    -- 'insufficient' = no usable evidence, the model was not called.
    basis           text CHECK (basis IN ('grounded', 'general', 'insufficient')),
    model           text,
    input_tokens    integer,
    output_tokens   integer,
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (conversation_id, user_id) REFERENCES assistant_conversations (id, user_id) ON DELETE CASCADE
);
CREATE INDEX messages_conversation ON assistant_messages (conversation_id, created_at);
-- Daily quota check counts a student's user messages per day.
CREATE INDEX messages_user_day ON assistant_messages (user_id, created_at) WHERE role = 'user';

-- Which excerpts an assistant message cited. Deleting a document (and so its chunks) removes these rows:
-- the excerpt text is never copied here.
CREATE TABLE assistant_message_sources (
    message_id uuid NOT NULL,
    user_id    uuid NOT NULL,
    chunk_id   uuid NOT NULL,
    ref        integer NOT NULL,     -- the [n] the answer used
    score      real NOT NULL,
    PRIMARY KEY (message_id, ref),
    FOREIGN KEY (message_id, user_id) REFERENCES assistant_messages (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (chunk_id, user_id) REFERENCES document_chunks (id, user_id) ON DELETE CASCADE
);
