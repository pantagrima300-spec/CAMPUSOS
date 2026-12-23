-- Phase 8: Insights. Analytics are computed on read from existing tables, so the only thing stored is a
-- usage log for the optional AI explanation, which bounds cost per student. It holds no text.
CREATE TABLE insights_ai_uses (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX insights_ai_uses_user ON insights_ai_uses (user_id, created_at DESC);
