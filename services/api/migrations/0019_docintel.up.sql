-- Evolution Phase 5, slice A: document intelligence. Everything here is DERIVED from a student's own
-- document (documents.extracted_text) by a deterministic, versioned analysis, and every item carries
-- provenance (page, method) and a confidence. Nothing here is authoritative until the student confirms it.
CREATE TABLE document_analyses (
    document_id       uuid PRIMARY KEY,
    user_id           uuid NOT NULL,
    engine_version    text NOT NULL,
    status            text NOT NULL CHECK (status IN ('ready', 'needs_review')),
    doc_type          text NOT NULL CHECK (doc_type IN ('syllabus', 'lecture_notes', 'past_paper', 'assignment', 'other')),
    doc_type_method   text NOT NULL CHECK (doc_type_method IN ('rules', 'student')),
    doc_type_confidence real NOT NULL CHECK (doc_type_confidence BETWEEN 0 AND 1),
    doc_type_evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
    text_confidence   real NOT NULL CHECK (text_confidence BETWEEN 0 AND 1),
    metadata          jsonb NOT NULL DEFAULT '{}'::jsonb,
    analysed_at       timestamptz NOT NULL DEFAULT now(),
    reviewed_at       timestamptz,
    UNIQUE (document_id, user_id),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);

CREATE TABLE document_pages (
    document_id uuid NOT NULL,
    user_id     uuid NOT NULL,
    page_number integer NOT NULL CHECK (page_number >= 1),
    chars       integer NOT NULL CHECK (chars >= 0),
    confidence  real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
    method      text NOT NULL,                     -- how the text was obtained, e.g. text_layer
    flags       text[] NOT NULL DEFAULT '{}',      -- low_text, garbled, table_suspected, math_suspected, figure_suspected
    PRIMARY KEY (document_id, page_number),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);

CREATE TABLE document_extractions (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id    uuid NOT NULL,
    user_id        uuid NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('heading', 'syllabus_item', 'metadata')),
    level          text NOT NULL DEFAULT '' CHECK (level IN ('', 'unit', 'topic', 'subtopic')),
    position       integer NOT NULL CHECK (position >= 0),
    parent_position integer,
    label          text NOT NULL DEFAULT '',        -- metadata key (course_code, credits, year)
    value          text NOT NULL CHECK (char_length(value) BETWEEN 1 AND 300),
    original_value text,                            -- set when the student corrected the value
    page_number    integer,
    confidence     real NOT NULL CHECK (confidence BETWEEN 0 AND 1),
    method         text NOT NULL,
    status         text NOT NULL DEFAULT 'suggested' CHECK (status IN ('suggested', 'confirmed', 'rejected', 'corrected')),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE CASCADE
);
CREATE INDEX document_extractions_doc ON document_extractions (user_id, document_id, kind, position);
