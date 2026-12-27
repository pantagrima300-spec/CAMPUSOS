CREATE TABLE optlab_experiments (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        text NOT NULL DEFAULT '' CHECK (char_length(name) <= 80),
    config      jsonb NOT NULL,
    status      text NOT NULL CHECK (status IN ('queued', 'running', 'done', 'failed')),
    error       text,
    report      jsonb,
    meta        jsonb,
    created_at  timestamptz NOT NULL DEFAULT now(),
    started_at  timestamptz,
    finished_at timestamptz,
    UNIQUE (id, user_id),
    CHECK ((status = 'done') = (report IS NOT NULL))
);
CREATE INDEX optlab_experiments_user ON optlab_experiments (user_id, created_at DESC);
