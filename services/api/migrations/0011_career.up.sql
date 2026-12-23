-- Phase 9: Career. Everything is entered by the student and private to them. CampusOS ships no listings,
-- fetches nothing from the URLs stored here, and verifies none of it.

CREATE TABLE dsa_items (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title             text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160),
    topic             text NOT NULL CHECK (topic IN ('arrays','strings','hashing','two_pointers','sliding_window','linked_list','stack_queue','recursion','sorting_searching','trees','heaps','graphs','dp','greedy','bit_manipulation','math')),
    difficulty        smallint NOT NULL DEFAULT 2 CHECK (difficulty BETWEEN 1 AND 3),
    platform          text CHECK (platform IS NULL OR char_length(platform) BETWEEN 1 AND 40),
    url               text CHECK (url IS NULL OR char_length(url) BETWEEN 8 AND 500),
    status            text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo','attempted','solved','revisit')),
    notes             text CHECK (notes IS NULL OR char_length(notes) <= 2000),
    solved_at         timestamptz,
    last_practiced_at timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX dsa_items_user ON dsa_items (user_id, topic, status);

CREATE TABLE projects (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title      text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
    summary    text NOT NULL DEFAULT '' CHECK (char_length(summary) <= 1000),
    role       text CHECK (role IS NULL OR char_length(role) BETWEEN 1 AND 80),
    tech       text[] NOT NULL DEFAULT '{}' CHECK (cardinality(tech) <= 10),
    repo_url   text CHECK (repo_url IS NULL OR char_length(repo_url) BETWEEN 8 AND 500),
    demo_url   text CHECK (demo_url IS NULL OR char_length(demo_url) BETWEEN 8 AND 500),
    status     text NOT NULL DEFAULT 'building' CHECK (status IN ('idea','building','shipped')),
    highlights text[] NOT NULL DEFAULT '{}' CHECK (cardinality(highlights) <= 5),
    featured   boolean NOT NULL DEFAULT false,
    started_on date,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX projects_user ON projects (user_id, created_at DESC);

CREATE TABLE opportunities (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('internship','job','hackathon','scholarship','competition','other')),
    title        text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160),
    organisation text NOT NULL DEFAULT '' CHECK (char_length(organisation) <= 120),
    url          text CHECK (url IS NULL OR char_length(url) BETWEEN 8 AND 500),
    source_label text NOT NULL CHECK (char_length(source_label) BETWEEN 1 AND 120), -- where the student found it
    location     text CHECK (location IS NULL OR char_length(location) BETWEEN 1 AND 80),
    deadline     timestamptz,
    status       text NOT NULL DEFAULT 'saved' CHECK (status IN ('saved','applying','applied','interview','offer','rejected','withdrawn','ignored')),
    applied_at   timestamptz,
    notes        text CHECK (notes IS NULL OR char_length(notes) <= 2000),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);
CREATE INDEX opportunities_user ON opportunities (user_id, status, deadline);

CREATE TABLE opportunity_events (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL,
    opportunity_id uuid NOT NULL,
    kind           text NOT NULL CHECK (kind IN ('status_change','online_assessment','interview','note')),
    at             timestamptz NOT NULL DEFAULT now(),
    note           text CHECK (note IS NULL OR char_length(note) <= 500),
    status_to      text CHECK (status_to IS NULL OR status_to IN ('saved','applying','applied','interview','offer','rejected','withdrawn','ignored')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (opportunity_id, user_id) REFERENCES opportunities (id, user_id) ON DELETE CASCADE
);
CREATE INDEX opportunity_events_opp ON opportunity_events (opportunity_id, at DESC);
CREATE INDEX opportunity_events_user_at ON opportunity_events (user_id, at);

CREATE TABLE career_checklist (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key     text NOT NULL CHECK (key IN ('resume','github','linkedin','aptitude','cs_fundamentals','mock_interview','hr_questions')),
    done_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

CREATE TRIGGER dsa_items_updated BEFORE UPDATE ON dsa_items FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER projects_updated BEFORE UPDATE ON projects FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER opportunities_updated BEFORE UPDATE ON opportunities FOR EACH ROW EXECUTE FUNCTION set_updated_at();
