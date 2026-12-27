ALTER TABLE question_attempts ADD CONSTRAINT question_attempts_id_user UNIQUE (id, user_id);

CREATE TABLE diagnosis_feedback (
    user_id            uuid NOT NULL,
    attempt_id         uuid NOT NULL,
    shown_category     text NOT NULL CHECK (shown_category IN ('calculation_error', 'missing_prerequisite', 'conceptual_misunderstanding', 'careless_slip', 'unclear')),
    shown_label        text NOT NULL CHECK (shown_label IN ('likely', 'possible', 'unclear')),
    verdict            text NOT NULL CHECK (verdict IN ('agree', 'disagree', 'unsure')),
    corrected_category text CHECK (corrected_category IS NULL OR corrected_category IN ('calculation_error', 'missing_prerequisite', 'conceptual_misunderstanding', 'careless_slip', 'unclear')),
    engine_version     text NOT NULL,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attempt_id),
    UNIQUE (attempt_id, user_id),
    CHECK (verdict = 'disagree' OR corrected_category IS NULL),
    FOREIGN KEY (attempt_id, user_id) REFERENCES question_attempts (id, user_id) ON DELETE CASCADE
);
