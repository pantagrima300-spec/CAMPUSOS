-- Phase 7: Coding Arena. A student's own problems and test cases, and their submissions.
-- Submissions are queued here and executed by the separate code-runner service; no student code ever runs
-- in the API process. All rows are owned by a student (user_id) with composite foreign keys.

CREATE TABLE coding_problems (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title         text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    statement     text NOT NULL CHECK (char_length(statement) BETWEEN 1 AND 8000),
    difficulty    smallint NOT NULL DEFAULT 2 CHECK (difficulty BETWEEN 1 AND 3),
    time_limit_ms integer NOT NULL DEFAULT 2000 CHECK (time_limit_ms BETWEEN 500 AND 10000),
    memory_mb     integer NOT NULL DEFAULT 128 CHECK (memory_mb BETWEEN 32 AND 256),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);
CREATE INDEX coding_problems_user ON coding_problems (user_id, created_at DESC);
CREATE TRIGGER coding_problems_updated BEFORE UPDATE ON coding_problems FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE coding_tests (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    problem_id      uuid NOT NULL,
    user_id         uuid NOT NULL,
    position        smallint NOT NULL CHECK (position >= 1),
    input           text NOT NULL CHECK (char_length(input) <= 20000),
    expected_output text NOT NULL CHECK (char_length(expected_output) <= 20000),
    UNIQUE (problem_id, position),
    FOREIGN KEY (problem_id, user_id) REFERENCES coding_problems (id, user_id) ON DELETE CASCADE
);

-- kind 'run' executes the code once on the student's own input and grades nothing; 'submit' judges it against a
-- problem's tests. The problem title is copied so history survives deleting the problem.
CREATE TABLE coding_submissions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    problem_id    uuid,
    problem_title text,
    kind          text NOT NULL CHECK (kind IN ('run', 'submit')),
    language      text NOT NULL CHECK (language IN ('python', 'javascript')),
    source        text NOT NULL CHECK (char_length(source) BETWEEN 1 AND 16000),
    stdin         text NOT NULL DEFAULT '' CHECK (char_length(stdin) <= 20000),
    status        text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done')),
    verdict       text CHECK (verdict IN ('accepted', 'wrong_answer', 'time_limit', 'memory_limit', 'output_limit', 'runtime_error', 'internal_error', 'ran')),
    passed        integer NOT NULL DEFAULT 0,
    total         integer NOT NULL DEFAULT 0,
    max_time_ms   integer NOT NULL DEFAULT 0,
    error         text,
    attempts      smallint NOT NULL DEFAULT 0,
    locked_until  timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    started_at    timestamptz,
    finished_at   timestamptz,
    UNIQUE (id, user_id),
    FOREIGN KEY (problem_id, user_id) REFERENCES coding_problems (id, user_id) ON DELETE SET NULL (problem_id),
    CHECK ((status = 'done') = (verdict IS NOT NULL)),
    CHECK ((kind = 'submit') = (problem_title IS NOT NULL))
);
CREATE INDEX coding_submissions_user ON coding_submissions (user_id, created_at DESC);
CREATE INDEX coding_submissions_problem ON coding_submissions (user_id, problem_id, created_at DESC);
CREATE INDEX coding_submissions_queue ON coding_submissions (created_at) WHERE status <> 'done';

-- One row per test that was run. stdout and stderr are truncated copies for display.
CREATE TABLE coding_results (
    submission_id uuid NOT NULL,
    user_id       uuid NOT NULL,
    position      smallint NOT NULL,
    verdict       text NOT NULL CHECK (verdict IN ('accepted', 'wrong_answer', 'time_limit', 'memory_limit', 'output_limit', 'runtime_error', 'internal_error', 'ran', 'skipped')),
    time_ms       integer NOT NULL DEFAULT 0,
    stdout        text NOT NULL DEFAULT '',
    stderr        text NOT NULL DEFAULT '',
    input         text NOT NULL DEFAULT '', -- copies of the test as it was judged, truncated, so later edits cannot rewrite history
    expected      text NOT NULL DEFAULT '',
    PRIMARY KEY (submission_id, position),
    FOREIGN KEY (submission_id, user_id) REFERENCES coding_submissions (id, user_id) ON DELETE CASCADE
);
