DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM questions WHERE kind IN ('long', 'conceptual', 'interview')) THEN
        RAISE EXCEPTION 'questions of kind long/conceptual/interview exist; remove them before rolling back 0014';
    END IF;
END $$;

DROP TABLE IF EXISTS question_collection_items;
DROP TABLE IF EXISTS question_collections;

ALTER TABLE questions
    DROP CONSTRAINT questions_kind_check,
    DROP CONSTRAINT questions_written_answer_check,
    DROP COLUMN marks,
    DROP COLUMN estimated_minutes,
    DROP COLUMN hints;
ALTER TABLE questions
    ADD CHECK (kind IN ('mcq', 'numerical', 'short')),
    ADD CHECK ((kind = 'short') = (model_answer IS NOT NULL));

DELETE FROM schema_migrations WHERE version = '0014';
