DELETE FROM attendance_records a USING attendance_records b
 WHERE a.user_id = b.user_id AND a.subject_id = b.subject_id AND a.on_date = b.on_date AND a.id > b.id;
DROP INDEX IF EXISTS attendance_one_per_class;
ALTER TABLE attendance_records DROP COLUMN slot_id;
ALTER TABLE attendance_records ADD CONSTRAINT attendance_records_user_id_subject_id_on_date_key UNIQUE (user_id, subject_id, on_date);
