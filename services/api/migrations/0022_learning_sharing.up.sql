CREATE TABLE learning_sharing (
    user_id    uuid NOT NULL,
    room_id    uuid NOT NULL,
    metric     text NOT NULL CHECK (metric IN ('weekly_active_days', 'weekly_study_minutes')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, room_id, metric),
    FOREIGN KEY (room_id, user_id) REFERENCES room_members (room_id, user_id) ON DELETE CASCADE
);
CREATE INDEX learning_sharing_room ON learning_sharing (room_id);
