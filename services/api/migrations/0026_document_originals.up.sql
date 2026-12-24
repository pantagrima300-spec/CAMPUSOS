-- Evolution Phase 5 slice B: keep the uploaded file so a document can be reprocessed, and allow scanned PDFs
-- (no text layer) to be stored while they wait for OCR.

-- The original bytes, private to the student, deleted with the document (and so with the account).
CREATE TABLE document_originals (
    document_id uuid PRIMARY KEY,
    user_id     uuid NOT NULL,
    content     bytea NOT NULL CHECK (octet_length(content) > 0),
    sha256      text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);
CREATE INDEX document_originals_user ON document_originals (user_id);

-- Where the stored text came from, and whether a scan is waiting for OCR.
ALTER TABLE documents
    ADD COLUMN text_source text NOT NULL DEFAULT 'extracted' CHECK (text_source IN ('extracted', 'ocr_vision')),
    ADD COLUMN needs_ocr   boolean NOT NULL DEFAULT false;

-- One row per OCR run: the usage log behind the daily page quota, and a record of what was sent out.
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
