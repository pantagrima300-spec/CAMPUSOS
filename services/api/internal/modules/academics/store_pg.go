package academics

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore is the PostgreSQL implementation. Every statement filters on user_id;
// no method accepts a row id without also requiring the owner.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503":
			return ErrBadSubject // the composite (subject_id, user_id) key did not match
		case "23505":
			return ErrDuplicate
		}
	}
	return err
}

func collect[T any](rows pgx.Rows, scan func(pgx.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---- subjects ----

const subjectCols = `id::text, name, code, semester, credits::float8, colour, attendance_target`

func scanSubject(r pgx.Row) (Subject, error) {
	var s Subject
	var sem, target int16
	err := r.Scan(&s.ID, &s.Name, &s.Code, &sem, &s.Credits, &s.Colour, &target)
	s.Semester, s.AttendanceTarget = int(sem), int(target)
	return s, err
}

func (s *PGStore) ListSubjects(ctx Ctx, uid string, semester int) ([]Subject, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+subjectCols+` FROM subjects
		  WHERE user_id = $1::uuid AND ($2 = 0 OR semester = $2)
		  ORDER BY semester, lower(name) LIMIT $3`, uid, semester, maxListRows)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r pgx.Rows) (Subject, error) { return scanSubject(r) })
}

func (s *PGStore) CreateSubject(ctx Ctx, uid string, in SubjectInput) (Subject, error) {
	v, err := scanSubject(s.pool.QueryRow(ctx,
		`INSERT INTO subjects (user_id, name, code, semester, credits, colour, attendance_target)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7) RETURNING `+subjectCols,
		uid, in.Name, in.Code, in.Semester, in.Credits, in.Colour, in.AttendanceTarget))
	return v, mapErr(err)
}

func (s *PGStore) UpdateSubject(ctx Ctx, uid, id string, in SubjectInput) (Subject, error) {
	v, err := scanSubject(s.pool.QueryRow(ctx,
		`UPDATE subjects SET name=$3, code=$4, semester=$5, credits=$6, colour=$7, attendance_target=$8
		  WHERE id=$2::uuid AND user_id=$1::uuid RETURNING `+subjectCols,
		uid, id, in.Name, in.Code, in.Semester, in.Credits, in.Colour, in.AttendanceTarget))
	return v, mapErr(err)
}

func (s *PGStore) DeleteSubject(ctx Ctx, uid, id string) error {
	return deleteOwned(ctx, s.pool, "subjects", uid, id)
}

func deleteOwned(ctx Ctx, pool *pgxpool.Pool, table, uid, id string) error {
	// table is always a package constant, never client input.
	tag, err := pool.Exec(ctx, `DELETE FROM `+table+` WHERE id=$2::uuid AND user_id=$1::uuid`, uid, id)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- timetable ----

const slotCols = `id::text, subject_id::text, day_of_week, to_char(start_time,'HH24:MI'), to_char(end_time,'HH24:MI'), room, kind`

func scanSlot(r pgx.Row) (Slot, error) {
	var s Slot
	var dow int16
	err := r.Scan(&s.ID, &s.SubjectID, &dow, &s.StartTime, &s.EndTime, &s.Room, &s.Kind)
	s.DayOfWeek = int(dow)
	return s, err
}

func (s *PGStore) ListSlots(ctx Ctx, uid string) ([]Slot, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+slotCols+` FROM timetable_slots WHERE user_id=$1::uuid ORDER BY day_of_week, start_time LIMIT $2`, uid, maxListRows)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r pgx.Rows) (Slot, error) { return scanSlot(r) })
}

func (s *PGStore) CreateSlot(ctx Ctx, uid string, in SlotInput) (Slot, error) {
	v, err := scanSlot(s.pool.QueryRow(ctx,
		`INSERT INTO timetable_slots (user_id, subject_id, day_of_week, start_time, end_time, room, kind)
		 VALUES ($1::uuid, $2::uuid, $3, $4::time, $5::time, $6, $7) RETURNING `+slotCols,
		uid, in.SubjectID, in.DayOfWeek, in.StartTime, in.EndTime, in.Room, in.Kind))
	return v, mapErr(err)
}

func (s *PGStore) UpdateSlot(ctx Ctx, uid, id string, in SlotInput) (Slot, error) {
	v, err := scanSlot(s.pool.QueryRow(ctx,
		`UPDATE timetable_slots SET subject_id=$3::uuid, day_of_week=$4, start_time=$5::time, end_time=$6::time, room=$7, kind=$8
		  WHERE id=$2::uuid AND user_id=$1::uuid RETURNING `+slotCols,
		uid, id, in.SubjectID, in.DayOfWeek, in.StartTime, in.EndTime, in.Room, in.Kind))
	return v, mapErr(err)
}

func (s *PGStore) DeleteSlot(ctx Ctx, uid, id string) error {
	return deleteOwned(ctx, s.pool, "timetable_slots", uid, id)
}

// ---- assignments ----

const assignmentCols = `id::text, subject_id::text, title, notes, due_at, status, completed_at`

func scanAssignment(r pgx.Row) (Assignment, error) {
	var a Assignment
	err := r.Scan(&a.ID, &a.SubjectID, &a.Title, &a.Notes, &a.DueAt, &a.Status, &a.CompletedAt)
	return a, err
}

func (s *PGStore) ListAssignments(ctx Ctx, uid, status, subjectID string) ([]Assignment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+assignmentCols+` FROM assignments
		  WHERE user_id=$1::uuid AND ($2 = '' OR status = $2) AND ($3 = '' OR subject_id = NULLIF($3,'')::uuid)
		  ORDER BY (status = 'done'), due_at LIMIT $4`, uid, status, subjectID, maxListRows)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r pgx.Rows) (Assignment, error) { return scanAssignment(r) })
}

func (s *PGStore) CreateAssignment(ctx Ctx, uid string, in AssignmentInput) (Assignment, error) {
	v, err := scanAssignment(s.pool.QueryRow(ctx,
		`INSERT INTO assignments (user_id, subject_id, title, notes, due_at, status, completed_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, CASE WHEN $6 = 'done' THEN now() END) RETURNING `+assignmentCols,
		uid, in.SubjectID, in.Title, in.Notes, in.DueAt, in.Status))
	return v, mapErr(err)
}

func (s *PGStore) UpdateAssignment(ctx Ctx, uid, id string, in AssignmentInput) (Assignment, error) {
	v, err := scanAssignment(s.pool.QueryRow(ctx,
		`UPDATE assignments SET subject_id=$3::uuid, title=$4, notes=$5, due_at=$6, status=$7,
		        completed_at = CASE WHEN $7 = 'done' THEN COALESCE(completed_at, now()) END
		  WHERE id=$2::uuid AND user_id=$1::uuid RETURNING `+assignmentCols,
		uid, id, in.SubjectID, in.Title, in.Notes, in.DueAt, in.Status))
	return v, mapErr(err)
}

func (s *PGStore) SetAssignmentStatus(ctx Ctx, uid, id, status string) (Assignment, error) {
	v, err := scanAssignment(s.pool.QueryRow(ctx,
		`UPDATE assignments SET status=$3, completed_at = CASE WHEN $3 = 'done' THEN COALESCE(completed_at, now()) END
		  WHERE id=$2::uuid AND user_id=$1::uuid RETURNING `+assignmentCols, uid, id, status))
	return v, mapErr(err)
}

func (s *PGStore) DeleteAssignment(ctx Ctx, uid, id string) error {
	return deleteOwned(ctx, s.pool, "assignments", uid, id)
}

// ---- exams ----

const examCols = `id::text, subject_id::text, title, kind, starts_at, duration_minutes, location, syllabus_notes, max_marks::float8, marks_obtained::float8`

func scanExam(r pgx.Row) (Exam, error) {
	var e Exam
	var dur *int16
	err := r.Scan(&e.ID, &e.SubjectID, &e.Title, &e.Kind, &e.StartsAt, &dur, &e.Location, &e.SyllabusNotes, &e.MaxMarks, &e.MarksObtained)
	if dur != nil {
		d := int(*dur)
		e.DurationMinutes = &d
	}
	return e, err
}

func (s *PGStore) ListExams(ctx Ctx, uid, subjectID string) ([]Exam, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+examCols+` FROM exams
		  WHERE user_id=$1::uuid AND ($2 = '' OR subject_id = NULLIF($2,'')::uuid)
		  ORDER BY starts_at LIMIT $3`, uid, subjectID, maxListRows)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r pgx.Rows) (Exam, error) { return scanExam(r) })
}

func (s *PGStore) CreateExam(ctx Ctx, uid string, in ExamInput) (Exam, error) {
	v, err := scanExam(s.pool.QueryRow(ctx,
		`INSERT INTO exams (user_id, subject_id, title, kind, starts_at, duration_minutes, location, syllabus_notes, max_marks, marks_obtained)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING `+examCols,
		uid, in.SubjectID, in.Title, in.Kind, in.StartsAt, in.DurationMinutes, in.Location, in.SyllabusNotes, in.MaxMarks, in.MarksObtained))
	return v, mapErr(err)
}

func (s *PGStore) UpdateExam(ctx Ctx, uid, id string, in ExamInput) (Exam, error) {
	v, err := scanExam(s.pool.QueryRow(ctx,
		`UPDATE exams SET subject_id=$3::uuid, title=$4, kind=$5, starts_at=$6, duration_minutes=$7, location=$8,
		        syllabus_notes=$9, max_marks=$10, marks_obtained=$11
		  WHERE id=$2::uuid AND user_id=$1::uuid RETURNING `+examCols,
		uid, id, in.SubjectID, in.Title, in.Kind, in.StartsAt, in.DurationMinutes, in.Location, in.SyllabusNotes, in.MaxMarks, in.MarksObtained))
	return v, mapErr(err)
}

func (s *PGStore) DeleteExam(ctx Ctx, uid, id string) error {
	return deleteOwned(ctx, s.pool, "exams", uid, id)
}

// ---- attendance ----

const attendanceCols = `id::text, subject_id::text, to_char(on_date,'YYYY-MM-DD'), status`

func scanAttendance(r pgx.Row) (AttendanceRecord, error) {
	var a AttendanceRecord
	err := r.Scan(&a.ID, &a.SubjectID, &a.OnDate, &a.Status)
	return a, err
}

func (s *PGStore) ListAttendance(ctx Ctx, uid, subjectID, from, to string) ([]AttendanceRecord, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+attendanceCols+` FROM attendance_records
		  WHERE user_id=$1::uuid AND ($2 = '' OR subject_id = NULLIF($2,'')::uuid)
		    AND ($3 = '' OR on_date >= NULLIF($3,'')::date) AND ($4 = '' OR on_date <= NULLIF($4,'')::date)
		  ORDER BY on_date DESC LIMIT $5`, uid, subjectID, from, to, maxListRows*2)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r pgx.Rows) (AttendanceRecord, error) { return scanAttendance(r) })
}

func (s *PGStore) UpsertAttendance(ctx Ctx, uid string, in AttendanceInput) (AttendanceRecord, error) {
	v, err := scanAttendance(s.pool.QueryRow(ctx,
		`INSERT INTO attendance_records (user_id, subject_id, on_date, status)
		 VALUES ($1::uuid, $2::uuid, $3::date, $4)
		 ON CONFLICT (user_id, subject_id, on_date) DO UPDATE SET status = EXCLUDED.status
		 RETURNING `+attendanceCols, uid, in.SubjectID, in.OnDate, in.Status))
	return v, mapErr(err)
}

func (s *PGStore) DeleteAttendance(ctx Ctx, uid, id string) error {
	return deleteOwned(ctx, s.pool, "attendance_records", uid, id)
}

const countsSQL = `SELECT s.id::text, s.name, s.colour, s.attendance_target,
		COUNT(*) FILTER (WHERE a.status = 'present'),
		COUNT(*) FILTER (WHERE a.status = 'absent'),
		COUNT(*) FILTER (WHERE a.status = 'cancelled')
	FROM subjects s LEFT JOIN attendance_records a ON a.subject_id = s.id AND a.user_id = s.user_id
	WHERE s.user_id = $1::uuid AND ($2 = 0 OR s.semester = $2)
	GROUP BY s.id ORDER BY s.semester, lower(s.name)`

func scanCounts(r pgx.Rows) (AttendanceSummary, error) {
	var c AttendanceSummary
	var target int16
	var p, a, x int64
	err := r.Scan(&c.SubjectID, &c.Name, &c.Colour, &target, &p, &a, &x)
	c.Target, c.Present, c.Absent, c.Cancelled = int(target), int(p), int(a), int(x)
	return c, err
}

func (s *PGStore) AttendanceCounts(ctx Ctx, uid string) ([]AttendanceSummary, error) {
	rows, err := s.pool.Query(ctx, countsSQL, uid, 0)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanCounts)
}

// ---- overview ----

func (s *PGStore) Overview(ctx Ctx, uid string, day, now time.Time) (Overview, error) {
	o := Overview{Date: day.Format("2006-01-02")}
	dow := int(day.Weekday())
	if dow == 0 {
		dow = 7
	}

	rows, err := s.pool.Query(ctx,
		`SELECT t.id::text, t.subject_id::text, t.day_of_week, to_char(t.start_time,'HH24:MI'), to_char(t.end_time,'HH24:MI'),
		        t.room, t.kind, s.name, s.colour, a.status
		   FROM timetable_slots t
		   JOIN subjects s ON s.id = t.subject_id AND s.user_id = t.user_id
		   LEFT JOIN attendance_records a ON a.subject_id = t.subject_id AND a.user_id = t.user_id AND a.on_date = $3::date
		  WHERE t.user_id = $1::uuid AND t.day_of_week = $2
		  ORDER BY t.start_time`, uid, dow, o.Date)
	if err != nil {
		return o, err
	}
	o.TodayClasses, err = collect(rows, func(r pgx.Rows) (TodayClass, error) {
		var c TodayClass
		var d int16
		err := r.Scan(&c.ID, &c.SubjectID, &d, &c.StartTime, &c.EndTime, &c.Room, &c.Kind, &c.SubjectName, &c.SubjectColour, &c.Marked)
		c.DayOfWeek = int(d)
		return c, err
	})
	if err != nil {
		return o, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT `+assignmentCols+` FROM assignments
		  WHERE user_id=$1::uuid AND status <> 'done' AND due_at < $2 ORDER BY due_at LIMIT 100`,
		uid, now.AddDate(0, 0, 14))
	if err != nil {
		return o, err
	}
	if o.Assignments, err = collect(rows, func(r pgx.Rows) (Assignment, error) { return scanAssignment(r) }); err != nil {
		return o, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT `+examCols+` FROM exams
		  WHERE user_id=$1::uuid AND starts_at >= $2 AND starts_at < $3 ORDER BY starts_at LIMIT 100`,
		uid, now, now.AddDate(0, 0, 30))
	if err != nil {
		return o, err
	}
	if o.Exams, err = collect(rows, func(r pgx.Rows) (Exam, error) { return scanExam(r) }); err != nil {
		return o, err
	}

	// Attendance for the semester(s) of the student's current subjects, using the workspace semester.
	rows, err = s.pool.Query(ctx, countsSQL, uid, s.currentSemester(ctx, uid))
	if err != nil {
		return o, err
	}
	if o.Attendance, err = collect(rows, scanCounts); err != nil {
		return o, err
	}
	err = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM subjects WHERE user_id=$1::uuid`, uid).Scan(&o.Subjects)
	return o, err
}

// currentSemester returns the workspace semester, or 0 (all subjects) if none is set.
func (s *PGStore) currentSemester(ctx Ctx, uid string) int {
	var sem int16
	if err := s.pool.QueryRow(ctx, `SELECT current_semester FROM workspaces WHERE user_id=$1::uuid`, uid).Scan(&sem); err != nil {
		return 0
	}
	return int(sem)
}
