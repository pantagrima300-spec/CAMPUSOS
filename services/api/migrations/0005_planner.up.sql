-- Phase 3: Smart Study Planner. Student-owned, same isolation pattern as Phase 2:
-- children reference their parent through (id, user_id) composite keys.

CREATE TABLE topics (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id        uuid NOT NULL,
    title             text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    difficulty        smallint NOT NULL DEFAULT 3 CHECK (difficulty BETWEEN 1 AND 5),
    estimated_minutes integer NOT NULL DEFAULT 60 CHECK (estimated_minutes BETWEEN 15 AND 960),
    status            text NOT NULL DEFAULT 'not_started' CHECK (status IN ('not_started', 'in_progress', 'done')),
    sort_order        integer NOT NULL DEFAULT 0,
    last_studied_on   date,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX topics_user_subject_title ON topics (user_id, subject_id, lower(title));
CREATE INDEX topics_user_subject ON topics (user_id, subject_id, sort_order);

-- One row per student. Absent means "use the defaults in the API".
CREATE TABLE planner_settings (
    user_id            uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    max_minutes_per_day integer NOT NULL DEFAULT 240 CHECK (max_minutes_per_day BETWEEN 30 AND 720),
    session_minutes     integer NOT NULL DEFAULT 50 CHECK (session_minutes BETWEEN 15 AND 180),
    break_minutes       integer NOT NULL DEFAULT 10 CHECK (break_minutes BETWEEN 0 AND 60),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

-- Weekly recurring windows when the student is willing to study (wall-clock, like the timetable).
CREATE TABLE availability_windows (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day_of_week smallint NOT NULL CHECK (day_of_week BETWEEN 1 AND 7),
    start_time  time NOT NULL,
    end_time    time NOT NULL,
    CHECK (end_time > start_time)
);
CREATE INDEX availability_user_day ON availability_windows (user_id, day_of_week, start_time);

-- Scheduled study sessions. Wall-clock date and times, so a session means the same local time on every device.
CREATE TABLE study_sessions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    topic_id   uuid NOT NULL,
    on_date    date NOT NULL,
    start_time time NOT NULL,
    end_time   time NOT NULL,
    minutes    integer NOT NULL CHECK (minutes BETWEEN 1 AND 720),
    status     text NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'done', 'skipped')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (end_time > start_time),
    FOREIGN KEY (topic_id, user_id) REFERENCES topics (id, user_id) ON DELETE CASCADE
);
CREATE INDEX study_sessions_user_date ON study_sessions (user_id, on_date, start_time);
CREATE INDEX study_sessions_topic ON study_sessions (topic_id);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['topics', 'planner_settings', 'study_sessions'] LOOP
        EXECUTE format('CREATE TRIGGER %I_set_updated_at BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION set_updated_at()', t, t);
    END LOOP;
END $$;
