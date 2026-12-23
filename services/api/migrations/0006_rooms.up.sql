-- Phase 4: Group Study Rooms. Unlike earlier phases these tables are SHARED between students:
-- access is granted only through room_members rows, never by id alone. Every query in the
-- rooms module starts from a membership check, and non-members get 404.

CREATE TABLE study_rooms (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    university_id uuid REFERENCES universities(id) ON DELETE SET NULL, -- owner's workspace university; scopes discovery only
    title         text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 100),
    goal          text NOT NULL DEFAULT '' CHECK (char_length(goal) <= 500),
    subject_label text NOT NULL DEFAULT '' CHECK (char_length(subject_label) <= 100),
    visibility    text NOT NULL CHECK (visibility IN ('private', 'discoverable')),
    invite_code   text NOT NULL UNIQUE CHECK (char_length(invite_code) = 10),
    status        text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
    last_seq      bigint NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    closed_at     timestamptz
);
CREATE INDEX study_rooms_discover ON study_rooms (university_id, created_at DESC) WHERE visibility = 'discoverable' AND status = 'open';
CREATE INDEX study_rooms_owner ON study_rooms (owner_id);
CREATE TRIGGER study_rooms_updated BEFORE UPDATE ON study_rooms FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE room_members (
    room_id   uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    user_id   uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role      text NOT NULL CHECK (role IN ('owner', 'moderator', 'member')),
    joined_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, user_id)
);
CREATE INDEX room_members_user ON room_members (user_id);
-- exactly one owner per room
CREATE UNIQUE INDEX room_members_one_owner ON room_members (room_id) WHERE role = 'owner';

-- People removed by a moderator cannot rejoin by themselves.
CREATE TABLE room_removed (
    room_id    uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    removed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    removed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, user_id)
);

CREATE TABLE room_tasks (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id     uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    title       text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    status      text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'done')),
    assigned_to uuid,
    created_by  uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    -- an assignee must be a member of the same room; leaving the room unassigns the task
    FOREIGN KEY (room_id, assigned_to) REFERENCES room_members (room_id, user_id) ON DELETE SET NULL (assigned_to)
);
CREATE INDEX room_tasks_room ON room_tasks (room_id, created_at);
CREATE TRIGGER room_tasks_updated BEFORE UPDATE ON room_tasks FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE room_messages (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    seq        bigint GENERATED ALWAYS AS IDENTITY,
    room_id    uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    sender_id  uuid REFERENCES users(id) ON DELETE SET NULL, -- anonymised if the account is deleted
    content    text NOT NULL CHECK (char_length(content) BETWEEN 1 AND 2000),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX room_messages_room_seq ON room_messages (room_id, seq DESC);

CREATE TABLE room_resources (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id    uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    title      text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    url        text NOT NULL CHECK (char_length(url) <= 2048 AND url ~* '^https?://'),
    added_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX room_resources_room ON room_resources (room_id, created_at);

-- One timer per room. The server is the only clock: clients render from ends_at / remaining_seconds.
CREATE TABLE room_timers (
    room_id           uuid PRIMARY KEY REFERENCES study_rooms(id) ON DELETE CASCADE,
    phase             text NOT NULL DEFAULT 'focus' CHECK (phase IN ('focus', 'break')),
    status            text NOT NULL DEFAULT 'idle' CHECK (status IN ('idle', 'running', 'paused')),
    duration_seconds  integer NOT NULL DEFAULT 0 CHECK (duration_seconds BETWEEN 0 AND 10800),
    ends_at           timestamptz,
    remaining_seconds integer,
    updated_by        uuid REFERENCES users(id) ON DELETE SET NULL,
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK ((status = 'running') = (ends_at IS NOT NULL)),
    CHECK ((status = 'paused') = (remaining_seconds IS NOT NULL))
);

-- Ordered event log so a reconnecting client can catch up from the last sequence it saw.
CREATE TABLE room_events (
    room_id    uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    seq        bigint NOT NULL,
    type       text NOT NULL,
    payload    jsonb NOT NULL DEFAULT '{}',
    sender_id  uuid, -- set for chat messages so each recipient's block list can be applied
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (room_id, seq)
);

CREATE TABLE room_reports (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    room_id     uuid NOT NULL REFERENCES study_rooms(id) ON DELETE CASCADE,
    reporter_id uuid REFERENCES users(id) ON DELETE SET NULL,
    target_type text NOT NULL CHECK (target_type IN ('message', 'user', 'room')),
    target_id   uuid,
    reason      text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX room_reports_room ON room_reports (room_id, created_at DESC);

-- A student's personal block list: hides the other student's chat from them and keeps that
-- student out of rooms they own.
CREATE TABLE user_blocks (
    blocker_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    blocked_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (blocker_id, blocked_id),
    CHECK (blocker_id <> blocked_id)
);
