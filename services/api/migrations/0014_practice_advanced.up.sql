-- Evolution Phase 2 (slice A): richer question kinds, marks, estimated time, hints and personal
-- collections. Everything stays student-entered; nothing here is presented as official.
--
-- New kinds long, conceptual and interview are self-assessed exactly like short: the student writes
-- a model answer and judges their own attempt. mcq and numerical stay server-graded.
-- Programming practice lives in the Coding Arena and is deliberately not duplicated here.

-- The 0008 CHECKs on kind were unnamed, so find them by definition (the only ones that mention 'short').
DO $$
DECLARE c record;
BEGIN
    FOR c IN SELECT conname FROM pg_constraint
              WHERE conrelid = 'questions'::regclass AND contype = 'c'
                AND pg_get_constraintdef(oid) LIKE '%''short''%' LOOP
        EXECUTE format('ALTER TABLE questions DROP CONSTRAINT %I', c.conname);
    END LOOP;
END $$;

ALTER TABLE questions
    ADD CONSTRAINT questions_kind_check CHECK (kind IN ('mcq', 'numerical', 'short', 'long', 'conceptual', 'interview')),
    ADD CONSTRAINT questions_written_answer_check CHECK ((kind IN ('short', 'long', 'conceptual', 'interview')) = (model_answer IS NOT NULL)),
    ADD COLUMN marks              smallint CHECK (marks IS NULL OR marks BETWEEN 1 AND 100),
    ADD COLUMN estimated_minutes  smallint CHECK (estimated_minutes IS NULL OR estimated_minutes BETWEEN 1 AND 240),
    ADD COLUMN hints              text[] NOT NULL DEFAULT '{}' CHECK (cardinality(hints) <= 3);

CREATE TABLE question_collections (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description text CHECK (description IS NULL OR char_length(description) <= 500),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);
CREATE UNIQUE INDEX question_collections_name ON question_collections (user_id, lower(name));

CREATE TABLE question_collection_items (
    collection_id uuid NOT NULL,
    question_id   uuid NOT NULL,
    user_id       uuid NOT NULL,
    added_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (collection_id, question_id),
    FOREIGN KEY (collection_id, user_id) REFERENCES question_collections (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE CASCADE
);
CREATE INDEX question_collection_items_question ON question_collection_items (user_id, question_id);

CREATE TRIGGER question_collections_updated BEFORE UPDATE ON question_collections FOR EACH ROW EXECUTE FUNCTION set_updated_at();
