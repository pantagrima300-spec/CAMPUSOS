-- Evolution Phase 7C: private learning goals. A goal stores only what the student chose (a kind, a target and a
-- date range). Progress is never stored or typed in: it is computed on read from the planner, study sessions and
-- practice answers the student already has. Rollback: down/0025_learning_goals.down.sql (manual).
CREATE TABLE learning_goals (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('topics_done', 'practice_days', 'study_minutes')),
    subject_id uuid,
    title      text NOT NULL DEFAULT '' CHECK (char_length(title) <= 80),
    target     integer NOT NULL CHECK (target BETWEEN 1 AND 100000),
    start_date date NOT NULL,
    due_date   date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (due_date >= start_date),
    CHECK ((kind = 'topics_done') = (subject_id IS NOT NULL)),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE
);
CREATE INDEX learning_goals_user ON learning_goals (user_id, due_date);
CREATE TRIGGER learning_goals_set_updated_at BEFORE UPDATE ON learning_goals FOR EACH ROW EXECUTE FUNCTION set_updated_at();
