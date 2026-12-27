ALTER TABLE question_attempts ADD COLUMN confidence smallint CHECK (confidence IS NULL OR confidence BETWEEN 1 AND 3);
