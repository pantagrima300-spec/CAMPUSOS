-- Evolution Phase 6, slice B: a student's verdict on a coding-submission diagnosis (see 0020 for practice answers).
-- Diagnoses are computed on request and not stored.
CREATE TABLE coding_diagnosis_feedback (
    user_id            uuid NOT NULL,
    submission_id      uuid NOT NULL PRIMARY KEY,
    shown_category     text NOT NULL CHECK (shown_category IN ('syntax_error', 'runtime_error', 'complexity_issue', 'output_format', 'edge_case_failure', 'logic_error', 'unclear')),
    shown_label        text NOT NULL CHECK (shown_label IN ('likely', 'possible', 'unclear')),
    verdict            text NOT NULL CHECK (verdict IN ('agree', 'disagree', 'unsure')),
    corrected_category text CHECK (corrected_category IS NULL OR corrected_category IN ('syntax_error', 'runtime_error', 'complexity_issue', 'output_format', 'edge_case_failure', 'logic_error', 'unclear')),
    engine_version     text NOT NULL,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    CHECK (verdict = 'disagree' OR corrected_category IS NULL),
    FOREIGN KEY (submission_id, user_id) REFERENCES coding_submissions (id, user_id) ON DELETE CASCADE
);
