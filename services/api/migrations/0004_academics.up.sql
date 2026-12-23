-- Phase 2: Academic Command Center. All rows are owned by a student (user_id).
-- Child tables reference subjects through (subject_id, user_id), so the database itself
-- refuses a row that points at another student's subject.

CREATE TABLE subjects (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name              text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    code              text CHECK (code IS NULL OR char_length(code) <= 24),
    semester          smallint NOT NULL CHECK (semester BETWEEN 1 AND 24),
    credits           numeric(4,1) CHECK (credits IS NULL OR (credits >= 0 AND credits <= 40)),
    colour            text NOT NULL DEFAULT '#4f46e5' CHECK (colour ~ '^#[0-9a-fA-F]{6}$'),
    attendance_target smallint NOT NULL DEFAULT 75 CHECK (attendance_target BETWEEN 1 AND 100),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);
CREATE UNIQUE INDEX subjects_user_name_sem ON subjects (user_id, lower(name), semester);
CREATE INDEX subjects_user_semester ON subjects (user_id, semester);

CREATE TABLE timetable_slots (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id  uuid NOT NULL,
    day_of_week smallint NOT NULL CHECK (day_of_week BETWEEN 1 AND 7), -- ISO: 1 = Monday
    start_time  time NOT NULL,
    end_time    time NOT NULL,
    room        text CHECK (room IS NULL OR char_length(room) <= 60),
    kind        text NOT NULL DEFAULT 'lecture' CHECK (kind IN ('lecture', 'lab', 'tutorial', 'other')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (end_time > start_time),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE
);
CREATE INDEX timetable_user_day ON timetable_slots (user_id, day_of_week, start_time);

CREATE TABLE assignments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id   uuid NOT NULL,
    title        text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    notes        text CHECK (notes IS NULL OR char_length(notes) <= 4000),
    due_at       timestamptz NOT NULL,
    status       text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'done')),
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CHECK ((status = 'done') = (completed_at IS NOT NULL)),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE
);
CREATE INDEX assignments_user_due ON assignments (user_id, due_at);

CREATE TABLE exams (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id       uuid NOT NULL,
    title            text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    kind             text NOT NULL DEFAULT 'other' CHECK (kind IN ('quiz', 'midterm', 'endterm', 'practical', 'other')),
    starts_at        timestamptz NOT NULL,
    duration_minutes smallint CHECK (duration_minutes IS NULL OR duration_minutes BETWEEN 1 AND 1440),
    location         text CHECK (location IS NULL OR char_length(location) <= 120),
    syllabus_notes   text CHECK (syllabus_notes IS NULL OR char_length(syllabus_notes) <= 4000),
    max_marks        numeric(7,2) CHECK (max_marks IS NULL OR max_marks > 0),
    marks_obtained   numeric(7,2) CHECK (marks_obtained IS NULL OR marks_obtained >= 0),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (marks_obtained IS NULL OR (max_marks IS NOT NULL AND marks_obtained <= max_marks)),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE
);
CREATE INDEX exams_user_start ON exams (user_id, starts_at);

-- Self-tracked attendance. One record per subject per day (a known simplification:
-- a double lab counts once). 'cancelled' classes are ignored in percentages.
CREATE TABLE attendance_records (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id uuid NOT NULL,
    on_date    date NOT NULL,
    status     text NOT NULL CHECK (status IN ('present', 'absent', 'cancelled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, subject_id, on_date),
    FOREIGN KEY (subject_id, user_id) REFERENCES subjects (id, user_id) ON DELETE CASCADE
);

DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['subjects', 'timetable_slots', 'assignments', 'exams', 'attendance_records'] LOOP
        EXECUTE format('CREATE TRIGGER %I_set_updated_at BEFORE UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION set_updated_at()', t, t);
    END LOOP;
END $$;
