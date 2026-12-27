CREATE TABLE document_originals (
    document_id uuid PRIMARY KEY,
    user_id     uuid NOT NULL,
    content     bytea NOT NULL CHECK (octet_length(content) > 0),
    sha256      text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);
CREATE INDEX document_originals_user ON document_originals (user_id);

ALTER TABLE documents
    ADD COLUMN text_source text NOT NULL DEFAULT 'extracted' CHECK (text_source IN ('extracted', 'ocr_vision')),
    ADD COLUMN needs_ocr   boolean NOT NULL DEFAULT false;

CREATE TABLE document_ocr_runs (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    document_id uuid NOT NULL,
    pages       integer NOT NULL CHECK (pages >= 1),
    model       text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);
CREATE INDEX document_ocr_runs_user_time ON document_ocr_runs (user_id, created_at DESC);
