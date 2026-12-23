-- Evolution Phase 3, slice A: the student says how sure they were before seeing the result.
-- 1 = guessing, 2 = fairly sure, 3 = very sure. Optional: older attempts and students who skip it have NULL.
-- It is the student's own report; it is never treated as verified knowledge.
-- Rollback: down/0017_confidence.down.sql (manual).
ALTER TABLE question_attempts ADD COLUMN confidence smallint CHECK (confidence IS NULL OR confidence BETWEEN 1 AND 3);
