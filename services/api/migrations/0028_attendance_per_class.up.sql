ALTER TABLE attendance_records ADD COLUMN slot_id uuid REFERENCES timetable_slots(id) ON DELETE SET NULL;
ALTER TABLE attendance_records DROP CONSTRAINT attendance_records_user_id_subject_id_on_date_key;
CREATE UNIQUE INDEX attendance_one_per_class
    ON attendance_records (user_id, subject_id, on_date, COALESCE(slot_id, '00000000-0000-0000-0000-000000000000'::uuid));
