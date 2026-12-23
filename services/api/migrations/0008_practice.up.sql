-- Phase 6: PracticeLab foundation. A student's own question bank, practice sessions and attempts.
-- Every row is owned by a student (user_id) and composite foreign keys make the database itself
-- refuse a row that points at another student's subject, topic, question or session.
-- No questions are shipped: the bank contains only what the student types in.

CREATE TABLE questions (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id       uuid NOT NULL,
    topic_id         uuid,
    department_id    uuid REFERENCES departments(id) ON DELETE SET NULL, -- copied from the workspace when created
    unit             text CHECK (unit IS NULL OR char_length(unit) BETWEEN 1 AND 120),
    kind             text NOT NULL CHECK (kind IN ('mcq', 'numerical', 'short')),
    prompt           text NOT NULL CHECK (char_length(prompt) BETWEEN 1 AND 4000),
    difficulty       smallint NOT NULL DEFAULT 2 CHECK (difficulty BETWEEN 1 AND 3),
    source_kind      text NOT NULL DEFAULT 'own' CHECK (source_kind IN ('own', 'pyq', 'textbook', 'other')),
    source_year      smallint CHECK (source_year IS NULL OR source_year BETWEEN 1990 AND 2100),
    source_label     text CHECK (source_label IS NULL OR char_length(source_label) BETWEEN 1 AND 120),
    explanation      text CHECK (explanation IS NULL OR char_length(explanation) <= 4000),
    model_answer     text CHECK (model_answer IS NULL OR char_length(model_answer) BETWEEN 1 AND 4000),
    numeric_answer   double precision,
    numeric_tolerance double precision CHECK (numeric_tolerance IS NULL OR numeric_tolerance >= 0),
    tags             text[] NOT NULL DEFAULT '{}' CHECK (cardinality(tags) <= 8),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (topic_id, user_id) REFERENCES topics (id, user_id) ON DELETE SET NULL (topic_id),
    CHECK (source_kind = 'pyq' OR source_year IS NULL),
    CHECK (source_kind <> 'pyq' OR source_year IS NOT NULL),
    CHECK (kind <> 'numerical' OR (numeric_answer IS NOT NULL AND numeric_tolerance IS NOT NULL)),
    CHECK (kind = 'numerical' OR (numeric_answer IS NULL AND numeric_tolerance IS NULL)),
    CHECK ((kind = 'short') = (model_answer IS NOT NULL))
);
CREATE INDEX questions_user_subject ON questions (user_id, subject_id, created_at DESC);
CREATE INDEX questions_user_created ON questions (user_id, created_at DESC);

CREATE TABLE question_options (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id uuid NOT NULL,
    user_id     uuid NOT NULL,
    position    smallint NOT NULL CHECK (position BETWEEN 1 AND 6),
    body        text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 500),
    is_correct  boolean NOT NULL DEFAULT false,
    UNIQUE (question_id, position),
    UNIQUE (id, question_id),
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX question_options_one_correct ON question_options (question_id) WHERE is_correct;

CREATE TABLE question_bookmarks (
    user_id     uuid NOT NULL,
    question_id uuid NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, question_id),
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE CASCADE
);

CREATE TABLE practice_sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    filters      jsonb NOT NULL DEFAULT '{}',
    status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    UNIQUE (id, user_id),
    CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);
CREATE INDEX practice_sessions_user ON practice_sessions (user_id, created_at DESC);

-- The questions chosen for a session, fixed when it starts so later edits to the filters or the
-- bank cannot reshuffle a session in progress.
CREATE TABLE practice_session_questions (
    session_id  uuid NOT NULL,
    user_id     uuid NOT NULL,
    position    smallint NOT NULL CHECK (position >= 1),
    question_id uuid NOT NULL,
    PRIMARY KEY (session_id, position),
    UNIQUE (session_id, question_id),
    FOREIGN KEY (session_id, user_id) REFERENCES practice_sessions (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE CASCADE
);

-- One graded answer per question per session. is_correct is decided when the answer is given, so
-- later edits to a question never rewrite history. Deleting a question deletes its attempts.
CREATE TABLE question_attempts (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL,
    session_id         uuid NOT NULL,
    question_id        uuid NOT NULL,
    selected_option_id uuid REFERENCES question_options(id) ON DELETE SET NULL,
    numeric_response   double precision,
    self_correct       boolean,
    is_correct         boolean NOT NULL,
    seconds            integer CHECK (seconds IS NULL OR seconds BETWEEN 0 AND 7200), -- reported by the client, not verified
    created_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (session_id, question_id),
    FOREIGN KEY (session_id, user_id) REFERENCES practice_sessions (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (question_id, user_id) REFERENCES questions (id, user_id) ON DELETE CASCADE
);
CREATE INDEX question_attempts_user_question ON question_attempts (user_id, question_id, created_at DESC);

CREATE TRIGGER questions_updated BEFORE UPDATE ON questions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
