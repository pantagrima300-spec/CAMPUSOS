-- Evolution Phase 6, slice A: students' verdicts on diagnoses. Diagnoses themselves are computed on request
-- from question_attempts and are NOT stored; only the student's feedback is, because it is the only
-- ground truth we can ever have about why an answer was wrong.
-- (id, user_id) is trivially unique because id is the primary key; the constraint only lets the feedback table
-- use a composite foreign key, so feedback can never point at another student's attempt.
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
