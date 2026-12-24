-- Actions the study assistant proposes. A proposal changes nothing: it is a row the student must confirm
-- (or ignore, cancel, or let expire). Confirming runs the same validated API call the app's own forms use, as
-- the student, so ownership checks, limits and audit logging all apply. The model's own words are never
-- executed: `params` holds validated, typed fields and `summary` is rendered by the server from them.

ALTER TABLE assistant_messages DROP CONSTRAINT assistant_messages_basis_check;
ALTER TABLE assistant_messages ADD CONSTRAINT assistant_messages_basis_check
    CHECK (basis IN ('grounded', 'general', 'insufficient', 'action'));

CREATE TABLE assistant_actions (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id uuid NOT NULL,
    message_id      uuid NOT NULL,
    kind            text NOT NULL CHECK (kind IN ('navigate', 'create_assignment', 'create_exam', 'add_study_topic')),
    params          jsonb NOT NULL,
    summary         text NOT NULL CHECK (char_length(summary) BETWEEN 1 AND 600),
    -- info: nothing to run (a link). proposed: waiting for the student. confirmed: ran successfully.
    -- failed: the student confirmed but the API refused it, so nothing changed. cancelled, expired: never ran.
    status          text NOT NULL DEFAULT 'proposed' CHECK (status IN ('info', 'proposed', 'confirmed', 'failed', 'cancelled', 'expired')),
    error           text CHECK (error IS NULL OR char_length(error) <= 300),
    from_documents  boolean NOT NULL DEFAULT false,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    decided_at      timestamptz,
    UNIQUE (id, user_id),
    FOREIGN KEY (message_id, user_id) REFERENCES assistant_messages (id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (conversation_id, user_id) REFERENCES assistant_conversations (id, user_id) ON DELETE CASCADE
);
CREATE INDEX assistant_actions_message_idx ON assistant_actions (message_id);
CREATE INDEX assistant_actions_user_idx ON assistant_actions (user_id, created_at DESC);
