package practice

import (
	"context"
	"sort"
	"time"
)

// latestWrong is true for a question whose most recent attempt was wrong.
const latestWrong = `(SELECT a.is_correct FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id ORDER BY a.created_at DESC LIMIT 1) = false`

const (
	ProgressDays     = 30
	MinUnitAttempts  = 3
	maxWeakUnits     = 5
	ProgressStatment = "Estimated from your own practice answers. Self-assessed answers are your own judgement, times are reported by your device, and a low or high figure on few attempts says little. This is not a measure of verified knowledge."
)

type Overall struct {
	Attempts           int  `json:"attempts"`
	Correct            int  `json:"correct"`
	Accuracy           *int `json:"accuracy"` // whole percent over all attempts, nil when none
	QuestionsAttempted int  `json:"questions_attempted"`
	CurrentlyRight     int  `json:"currently_right"` // most recent attempt right
	NeedsRevision      int  `json:"needs_revision"`  // most recent attempt wrong
	AvgSeconds         *int `json:"avg_seconds"`     // device-reported, nil when none
	TimedAttempts      int  `json:"timed_attempts"`  // attempts that carried a time
	ActiveDays         int  `json:"active_days"`     // days with at least one attempt in the window
}

type DayStat struct {
	Date     string `json:"date"` // UTC calendar day
	Attempts int    `json:"attempts"`
	Correct  int    `json:"correct"`
}

type SubjectStat struct {
	SubjectID     string `json:"subject_id"`
	Name          string `json:"name"`
	Colour        string `json:"colour"`
	Bank          int    `json:"bank"`
	Attempted     int    `json:"attempted"`
	Attempts      int    `json:"attempts"`
	Correct       int    `json:"correct"`
	Accuracy      *int   `json:"accuracy"`
	NeedsRevision int    `json:"needs_revision"`
}

type KindStat struct {
	Kind     string `json:"kind"`
	Attempts int    `json:"attempts"`
	Correct  int    `json:"correct"`
	Accuracy *int   `json:"accuracy"`
}

type UnitStat struct {
	SubjectID   string `json:"subject_id"`
	SubjectName string `json:"subject_name"`
	Unit        string `json:"unit"`
	Attempts    int    `json:"attempts"`
	Correct     int    `json:"correct"`
	Accuracy    int    `json:"accuracy"`
}

type Progress struct {
	Overall   Overall       `json:"overall"`
	Daily     []DayStat     `json:"daily"`
	Subjects  []SubjectStat `json:"subjects"`
	Kinds     []KindStat    `json:"kinds"`
	WeakUnits []UnitStat    `json:"weak_units"`
	Window    int           `json:"window_days"`
	Statement string        `json:"statement"`
}

// Percent is correct/total as a whole percent, or nil when total is zero.
func Percent(correct, total int) *int {
	if total <= 0 {
		return nil
	}
	p := (correct*100 + total/2) / total
	return &p
}

// FillDays returns exactly ProgressDays consecutive UTC days ending on now's day, using counts where a
// day has some and zeros elsewhere.
func FillDays(counts map[string]DayStat, now time.Time) []DayStat {
	out := make([]DayStat, 0, ProgressDays)
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for i := ProgressDays - 1; i >= 0; i-- {
		d := end.AddDate(0, 0, -i).Format("2006-01-02")
		st, ok := counts[d]
		if !ok {
			st = DayStat{Date: d}
		}
		out = append(out, st)
	}
	return out
}

// WeakestUnits keeps units with enough attempts to mean something, lowest accuracy first.
func WeakestUnits(units []UnitStat) []UnitStat {
	out := []UnitStat{}
	for _, u := range units {
		if u.Attempts >= MinUnitAttempts {
			u.Accuracy = *Percent(u.Correct, u.Attempts)
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Accuracy != out[j].Accuracy {
			return out[i].Accuracy < out[j].Accuracy
		}
		if out[i].Attempts != out[j].Attempts {
			return out[i].Attempts > out[j].Attempts
		}
		return out[i].SubjectName+out[i].Unit < out[j].SubjectName+out[j].Unit
	})
	if len(out) > maxWeakUnits {
		out = out[:maxWeakUnits]
	}
	return out
}

func (s *PGStore) Progress(ctx context.Context, uid, subjectID string, now time.Time) (Progress, error) {
	p := Progress{Window: ProgressDays, Statement: ProgressStatment, Subjects: []SubjectStat{}, Kinds: []KindStat{}, WeakUnits: []UnitStat{}}
	// $2 is the optional subject filter ('' = all subjects).
	const sf = ` AND ($2 = '' OR q.subject_id = NULLIF($2, '')::uuid)`
	const attempts = ` FROM question_attempts a JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id WHERE a.user_id = $1::uuid` + sf

	var avg *float64
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int, count(*) FILTER (WHERE a.is_correct)::int, count(DISTINCT a.question_id)::int,
	  avg(a.seconds)::float8, count(a.seconds)::int`+attempts, uid, subjectID).
		Scan(&p.Overall.Attempts, &p.Overall.Correct, &p.Overall.QuestionsAttempted, &avg, &p.Overall.TimedAttempts); err != nil {
		return p, err
	}
	p.Overall.Accuracy = Percent(p.Overall.Correct, p.Overall.Attempts)
	if avg != nil {
		v := int(*avg + 0.5)
		p.Overall.AvgSeconds = &v
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE l.is_correct)::int, count(*) FILTER (WHERE NOT l.is_correct)::int FROM (
	  SELECT DISTINCT ON (a.question_id) a.is_correct`+attempts+` ORDER BY a.question_id, a.created_at DESC) l`, uid, subjectID).
		Scan(&p.Overall.CurrentlyRight, &p.Overall.NeedsRevision); err != nil {
		return p, err
	}

	rows, err := s.pool.Query(ctx, `SELECT (a.created_at AT TIME ZONE 'UTC')::date::text, count(*)::int, count(*) FILTER (WHERE a.is_correct)::int`+attempts+
		` AND a.created_at >= $3 GROUP BY 1`, uid, subjectID, now.AddDate(0, 0, -ProgressDays).Truncate(24*time.Hour))
	if err != nil {
		return p, err
	}
	counts := map[string]DayStat{}
	for rows.Next() {
		var d DayStat
		if err := rows.Scan(&d.Date, &d.Attempts, &d.Correct); err != nil {
			rows.Close()
			return p, err
		}
		counts[d.Date] = d
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return p, err
	}
	p.Daily = FillDays(counts, now)
	for _, d := range p.Daily {
		if d.Attempts > 0 {
			p.Overall.ActiveDays++
		}
	}

	sr, err := s.pool.Query(ctx, `
SELECT sub.id::text, sub.name, sub.colour,
  (SELECT count(*) FROM questions q WHERE q.subject_id = sub.id AND q.user_id = sub.user_id)::int,
  (SELECT count(DISTINCT a.question_id) FROM question_attempts a JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id WHERE q.subject_id = sub.id AND a.user_id = sub.user_id)::int,
  (SELECT count(*) FROM question_attempts a JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id WHERE q.subject_id = sub.id AND a.user_id = sub.user_id)::int,
  (SELECT count(*) FROM question_attempts a JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id WHERE q.subject_id = sub.id AND a.user_id = sub.user_id AND a.is_correct)::int,
  (SELECT count(*) FROM questions q WHERE q.subject_id = sub.id AND q.user_id = sub.user_id AND `+latestWrong+`)::int
  FROM subjects sub WHERE sub.user_id = $1::uuid AND ($2 = '' OR sub.id = NULLIF($2, '')::uuid) ORDER BY lower(sub.name)`, uid, subjectID)
	if err != nil {
		return p, err
	}
	for sr.Next() {
		var st SubjectStat
		if err := sr.Scan(&st.SubjectID, &st.Name, &st.Colour, &st.Bank, &st.Attempted, &st.Attempts, &st.Correct, &st.NeedsRevision); err != nil {
			sr.Close()
			return p, err
		}
		if st.Bank == 0 {
			continue
		}
		st.Accuracy = Percent(st.Correct, st.Attempts)
		p.Subjects = append(p.Subjects, st)
	}
	sr.Close()
	if err := sr.Err(); err != nil {
		return p, err
	}

	kr, err := s.pool.Query(ctx, `SELECT q.kind, count(*)::int, count(*) FILTER (WHERE a.is_correct)::int`+attempts+` GROUP BY q.kind ORDER BY count(*) DESC, q.kind`, uid, subjectID)
	if err != nil {
		return p, err
	}
	for kr.Next() {
		var k KindStat
		if err := kr.Scan(&k.Kind, &k.Attempts, &k.Correct); err != nil {
			kr.Close()
			return p, err
		}
		k.Accuracy = Percent(k.Correct, k.Attempts)
		p.Kinds = append(p.Kinds, k)
	}
	kr.Close()
	if err := kr.Err(); err != nil {
		return p, err
	}

	ur, err := s.pool.Query(ctx, `SELECT sub.id::text, sub.name, q.unit, count(*)::int, count(*) FILTER (WHERE a.is_correct)::int
	  FROM question_attempts a JOIN questions q ON q.id = a.question_id AND q.user_id = a.user_id JOIN subjects sub ON sub.id = q.subject_id AND sub.user_id = q.user_id
	 WHERE a.user_id = $1::uuid AND q.unit IS NOT NULL`+sf+` GROUP BY sub.id, sub.name, q.unit`, uid, subjectID)
	if err != nil {
		return p, err
	}
	var units []UnitStat
	for ur.Next() {
		var u UnitStat
		if err := ur.Scan(&u.SubjectID, &u.SubjectName, &u.Unit, &u.Attempts, &u.Correct); err != nil {
			ur.Close()
			return p, err
		}
		units = append(units, u)
	}
	ur.Close()
	if err := ur.Err(); err != nil {
		return p, err
	}
	p.WeakUnits = WeakestUnits(units)
	return p, nil
}
