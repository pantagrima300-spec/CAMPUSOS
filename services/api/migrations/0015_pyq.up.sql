CREATE TABLE pyq_papers (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id  uuid NOT NULL,
    document_id uuid,
    title       text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160),
    exam_year   smallint NOT NULL CHECK (exam_year BETWEEN 1990 AND 2100),
    exam_label  text CHECK (exam_label IS NULL OR char_length(exam_label) BETWEEN 1 AND 80),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (document_id, user_id) REFERENCES documents (id, user_id) ON DELETE SET NULL (document_id)
);
CREATE INDEX pyq_papers_user_subject ON pyq_papers (user_id, subject_id, exam_year DESC);

CREATE TABLE pyq_questions (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL,
    paper_id    uuid NOT NULL,
    subject_id  uuid NOT NULL,
    position    smallint NOT NULL CHECK (position >= 1),
    label       text CHECK (label IS NULL OR char_length(label) BETWEEN 1 AND 20),
    prompt      text NOT NULL CHECK (char_length(prompt) BETWEEN 1 AND 4000),
    marks       smallint CHECK (marks IS NULL OR marks BETWEEN 1 AND 100),
    kind        text NOT NULL CHECK (kind IN ('mcq', 'numerical', 'short', 'long', 'conceptual', 'interview')),
    kind_method text NOT NULL DEFAULT 'heuristic' CHECK (kind_method IN ('heuristic', 'student')),
    status      text NOT NULL DEFAULT 'suggested' CHECK (status IN ('suggested', 'confirmed')),
    node_id     uuid,
    node_method text CHECK (node_method IN ('title_match', 'student')),
    node_confidence real CHECK (node_confidence IS NULL OR node_confidence BETWEEN 0 AND 1),
    question_id uuid,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    UNIQUE (paper_id, position),
    CHECK (node_id IS NOT NULL OR node_method IS NULL OR node_method IN ('title_match', 'student')),
    FOREIGN KEY (paper_id, user_id) REFERENCES pyq_papers (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (node_id, user_id) REFERENCES knowledge_nodes (id, user_id) ON DELETE SET NULL (node_id),
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE SET NULL (question_id)
);
CREATE INDEX pyq_questions_user_subject ON pyq_questions (user_id, subject_id, status);

CREATE TRIGGER pyq_questions_updated BEFORE UPDATE ON pyq_questions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
