package career

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is implemented by PGStore. Every statement filters by the student's id; ids alone never address a row.
type Store interface {
	ListDSA(ctx context.Context, uid, topic, status, q string) ([]DSAItem, error)
	CreateDSA(ctx context.Context, uid string, in DSAInput) (DSAItem, error)
	UpdateDSA(ctx context.Context, uid, id string, in DSAInput) (DSAItem, error)
	DeleteDSA(ctx context.Context, uid, id string) error

	ListProjects(ctx context.Context, uid string) ([]Project, error)
	CreateProject(ctx context.Context, uid string, in ProjectInput) (Project, error)
	UpdateProject(ctx context.Context, uid, id string, in ProjectInput) (Project, error)
	DeleteProject(ctx context.Context, uid, id string) error

	ListOpps(ctx context.Context, uid, status, kind, q string) ([]Opportunity, error)
	CreateOpp(ctx context.Context, uid string, in OppInput) (Opportunity, error)
	GetOpp(ctx context.Context, uid, id string) (Opportunity, error)
	UpdateOpp(ctx context.Context, uid, id string, in OppInput) (Opportunity, error)
	SetOppStatus(ctx context.Context, uid, id string, in StatusInput) (Opportunity, error)
	DeleteOpp(ctx context.Context, uid, id string) error
	AddEvent(ctx context.Context, uid, oppID string, in EventInput) (Opportunity, error)
	DeleteEvent(ctx context.Context, uid, oppID, eventID string) (Opportunity, error)

	Checklist(ctx context.Context, uid string) (map[string]bool, error)
	SetChecklist(ctx context.Context, uid, key string, done bool) error
	Snapshot(ctx context.Context, uid string, now time.Time) (Snapshot, error)
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func like(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// capped inserts only while the student is under limit, serialised per student so it cannot be raced past.
func (s *PGStore) capped(ctx context.Context, uid, table string, limit int, insert func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1 || ':' || $2))`, "career_"+table, uid); err != nil {
		return err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM `+table+` WHERE user_id = $1::uuid`, uid).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return ErrLimit
	}
	if err := insert(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ---- DSA ----

const dsaCols = `id::text, title, topic, difficulty, platform, url, status, notes, solved_at, last_practiced_at, created_at`

func scanDSA(row pgx.Row) (DSAItem, error) {
	var d DSAItem
	var diff int16
	err := row.Scan(&d.ID, &d.Title, &d.Topic, &diff, &d.Platform, &d.URL, &d.Status, &d.Notes, &d.SolvedAt, &d.LastPracticedAt, &d.CreatedAt)
	d.Difficulty = int(diff)
	return d, mapErr(err)
}

func nz(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *PGStore) ListDSA(ctx context.Context, uid, topic, status, q string) ([]DSAItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+dsaCols+` FROM dsa_items WHERE user_id = $1::uuid
	  AND ($2 = '' OR topic = $2) AND ($3 = '' OR status = $3) AND ($4 = '' OR title ILIKE $4 ESCAPE '\')
	  ORDER BY created_at DESC LIMIT 300`, uid, topic, status, qLike(q))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DSAItem{}
	for rows.Next() {
		d, err := scanDSA(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func qLike(q string) string {
	if q == "" {
		return ""
	}
	return like(q)
}

func (s *PGStore) CreateDSA(ctx context.Context, uid string, in DSAInput) (DSAItem, error) {
	var d DSAItem
	err := s.capped(ctx, uid, "dsa_items", MaxDSA, func(tx pgx.Tx) error {
		var err error
		d, err = scanDSA(tx.QueryRow(ctx, `INSERT INTO dsa_items (user_id, title, topic, difficulty, platform, url, status, notes, solved_at, last_practiced_at)
		  VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,$8, CASE WHEN $7 = 'solved' THEN now() END, CASE WHEN $7 <> 'todo' THEN now() END) RETURNING `+dsaCols,
			uid, in.Title, in.Topic, in.Difficulty, nz(in.Platform), nz(in.URL), in.Status, nz(in.Notes)))
		return err
	})
	return d, err
}

func (s *PGStore) UpdateDSA(ctx context.Context, uid, id string, in DSAInput) (DSAItem, error) {
	return scanDSA(s.pool.QueryRow(ctx, `UPDATE dsa_items SET title=$3, topic=$4, difficulty=$5, platform=$6, url=$7, notes=$8,
	  solved_at = CASE WHEN $9 = 'solved' AND status <> 'solved' THEN now() WHEN $9 IN ('todo','attempted') THEN NULL ELSE solved_at END,
	  last_practiced_at = CASE WHEN $9 <> status AND $9 <> 'todo' THEN now() ELSE last_practiced_at END,
	  status = $9
	  WHERE user_id = $1::uuid AND id = $2::uuid RETURNING `+dsaCols,
		uid, id, in.Title, in.Topic, in.Difficulty, nz(in.Platform), nz(in.URL), nz(in.Notes), in.Status))
}

func (s *PGStore) DeleteDSA(ctx context.Context, uid, id string) error {
	return deleteOne(ctx, s.pool, `DELETE FROM dsa_items WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
}

func deleteOne(ctx context.Context, pool *pgxpool.Pool, sql string, args ...any) error {
	tag, err := pool.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- projects ----

const projCols = `id::text, title, summary, role, tech, repo_url, demo_url, status, highlights, featured, to_char(started_on, 'YYYY-MM-DD'), created_at`

func scanProject(row pgx.Row) (Project, error) {
	var p Project
	if err := row.Scan(&p.ID, &p.Title, &p.Summary, &p.Role, &p.Tech, &p.RepoURL, &p.DemoURL, &p.Status, &p.Highlights, &p.Featured, &p.StartedOn, &p.CreatedAt); err != nil {
		return p, mapErr(err)
	}
	if p.Tech == nil {
		p.Tech = []string{}
	}
	if p.Highlights == nil {
		p.Highlights = []string{}
	}
	p.Gaps = ProjectGaps(p)
	return p, nil
}

func (s *PGStore) ListProjects(ctx context.Context, uid string) ([]Project, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+projCols+` FROM projects WHERE user_id = $1::uuid ORDER BY featured DESC, created_at DESC`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateProject(ctx context.Context, uid string, in ProjectInput) (Project, error) {
	var p Project
	err := s.capped(ctx, uid, "projects", MaxProjects, func(tx pgx.Tx) error {
		var err error
		p, err = scanProject(tx.QueryRow(ctx, `INSERT INTO projects (user_id, title, summary, role, tech, repo_url, demo_url, status, highlights, featured, started_on)
		  VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::date) RETURNING `+projCols,
			uid, in.Title, in.Summary, nz(in.Role), in.Tech, nz(in.RepoURL), nz(in.DemoURL), in.Status, in.Highlights, in.Featured, nz(in.StartedOn)))
		return err
	})
	return p, err
}

func (s *PGStore) UpdateProject(ctx context.Context, uid, id string, in ProjectInput) (Project, error) {
	return scanProject(s.pool.QueryRow(ctx, `UPDATE projects SET title=$3, summary=$4, role=$5, tech=$6, repo_url=$7, demo_url=$8, status=$9, highlights=$10, featured=$11, started_on=$12::date
	  WHERE user_id = $1::uuid AND id = $2::uuid RETURNING `+projCols,
		uid, id, in.Title, in.Summary, nz(in.Role), in.Tech, nz(in.RepoURL), nz(in.DemoURL), in.Status, in.Highlights, in.Featured, nz(in.StartedOn)))
}

func (s *PGStore) DeleteProject(ctx context.Context, uid, id string) error {
	return deleteOne(ctx, s.pool, `DELETE FROM projects WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
}

// ---- opportunities ----

const oppCols = `id::text, kind, title, organisation, url, source_label, location, deadline, status, applied_at, notes, created_at`

func scanOpp(row pgx.Row) (Opportunity, error) {
	var o Opportunity
	err := row.Scan(&o.ID, &o.Kind, &o.Title, &o.Organisation, &o.URL, &o.SourceLabel, &o.Location, &o.Deadline, &o.Status, &o.AppliedAt, &o.Notes, &o.CreatedAt)
	o.Events = []Event{}
	return o, mapErr(err)
}

func (s *PGStore) ListOpps(ctx context.Context, uid, status, kind, q string) ([]Opportunity, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+oppCols+` FROM opportunities WHERE user_id = $1::uuid
	  AND ($2 = '' OR status = $2) AND ($3 = '' OR kind = $3) AND ($4 = '' OR title ILIKE $4 ESCAPE '\' OR organisation ILIKE $4 ESCAPE '\')
	  ORDER BY CASE WHEN status IN ('saved','applying','applied','interview') THEN 0 ELSE 1 END, deadline NULLS LAST, created_at DESC LIMIT 300`,
		uid, status, kind, qLike(q))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Opportunity{}
	for rows.Next() {
		o, err := scanOpp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *PGStore) events(ctx context.Context, uid, oppID string) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, kind, at, note, status_to FROM opportunity_events WHERE user_id = $1::uuid AND opportunity_id = $2::uuid ORDER BY at DESC, created_at DESC`, uid, oppID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.At, &e.Note, &e.StatusTo); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *PGStore) GetOpp(ctx context.Context, uid, id string) (Opportunity, error) {
	o, err := scanOpp(s.pool.QueryRow(ctx, `SELECT `+oppCols+` FROM opportunities WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id))
	if err != nil {
		return o, err
	}
	o.Events, err = s.events(ctx, uid, id)
	return o, err
}

func (s *PGStore) CreateOpp(ctx context.Context, uid string, in OppInput) (Opportunity, error) {
	var id string
	err := s.capped(ctx, uid, "opportunities", MaxOpps, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO opportunities (user_id, kind, title, organisation, url, source_label, location, deadline, status, applied_at, notes)
		  VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9, CASE WHEN $9 = 'applied' THEN now() END, $10) RETURNING id::text`,
			uid, in.Kind, in.Title, in.Organisation, nz(in.URL), in.SourceLabel, nz(in.Location), in.Deadline, in.Status, nz(in.Notes)).Scan(&id); err != nil {
			return err
		}
		if in.Status != "saved" {
			_, err := tx.Exec(ctx, `INSERT INTO opportunity_events (user_id, opportunity_id, kind, status_to) VALUES ($1::uuid,$2::uuid,'status_change',$3)`, uid, id, in.Status)
			return err
		}
		return nil
	})
	if err != nil {
		return Opportunity{}, err
	}
	return s.GetOpp(ctx, uid, id)
}

func (s *PGStore) UpdateOpp(ctx context.Context, uid, id string, in OppInput) (Opportunity, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE opportunities SET kind=$3, title=$4, organisation=$5, url=$6, source_label=$7, location=$8, deadline=$9, notes=$10
	  WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id, in.Kind, in.Title, in.Organisation, nz(in.URL), in.SourceLabel, nz(in.Location), in.Deadline, nz(in.Notes))
	if err != nil {
		return Opportunity{}, err
	}
	if tag.RowsAffected() == 0 {
		return Opportunity{}, ErrNotFound
	}
	return s.GetOpp(ctx, uid, id)
}

func (s *PGStore) SetOppStatus(ctx context.Context, uid, id string, in StatusInput) (Opportunity, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Opportunity{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var prev string
	if err := tx.QueryRow(ctx, `SELECT status FROM opportunities WHERE user_id = $1::uuid AND id = $2::uuid FOR UPDATE`, uid, id).Scan(&prev); err != nil {
		return Opportunity{}, mapErr(err)
	}
	if prev != in.Status {
		if _, err := tx.Exec(ctx, `UPDATE opportunities SET status = $3, applied_at = CASE WHEN $3 = 'applied' AND applied_at IS NULL THEN now() ELSE applied_at END WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id, in.Status); err != nil {
			return Opportunity{}, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO opportunity_events (user_id, opportunity_id, kind, note, status_to) VALUES ($1::uuid,$2::uuid,'status_change',$3,$4)`, uid, id, nz(in.Note), in.Status); err != nil {
			return Opportunity{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Opportunity{}, err
	}
	return s.GetOpp(ctx, uid, id)
}

func (s *PGStore) DeleteOpp(ctx context.Context, uid, id string) error {
	return deleteOne(ctx, s.pool, `DELETE FROM opportunities WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
}

func (s *PGStore) AddEvent(ctx context.Context, uid, oppID string, in EventInput) (Opportunity, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Opportunity{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var n int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM opportunity_events WHERE opportunity_id = o.id AND user_id = o.user_id)::int
	  FROM opportunities o WHERE o.user_id = $1::uuid AND o.id = $2::uuid FOR UPDATE`, uid, oppID).Scan(&n); err != nil {
		return Opportunity{}, mapErr(err)
	}
	if n >= MaxEvents {
		return Opportunity{}, ErrLimit
	}
	if _, err := tx.Exec(ctx, `INSERT INTO opportunity_events (user_id, opportunity_id, kind, at, note) VALUES ($1::uuid,$2::uuid,$3,$4,$5)`, uid, oppID, in.Kind, in.At, nz(in.Note)); err != nil {
		return Opportunity{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Opportunity{}, err
	}
	return s.GetOpp(ctx, uid, oppID)
}

func (s *PGStore) DeleteEvent(ctx context.Context, uid, oppID, eventID string) (Opportunity, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM opportunity_events WHERE user_id = $1::uuid AND opportunity_id = $2::uuid AND id = $3::uuid AND kind <> 'status_change'`, uid, oppID, eventID)
	if err != nil {
		return Opportunity{}, err
	}
	if tag.RowsAffected() == 0 {
		return Opportunity{}, ErrNotFound // also the answer for a system status-change entry, which is history
	}
	return s.GetOpp(ctx, uid, oppID)
}

// ---- checklist and overview ----

func (s *PGStore) Checklist(ctx context.Context, uid string) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT key FROM career_checklist WHERE user_id = $1::uuid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		m[k] = true
	}
	return m, rows.Err()
}

func (s *PGStore) SetChecklist(ctx context.Context, uid, key string, done bool) error {
	var err error
	if done {
		_, err = s.pool.Exec(ctx, `INSERT INTO career_checklist (user_id, key) VALUES ($1::uuid,$2) ON CONFLICT DO NOTHING`, uid, key)
	} else {
		_, err = s.pool.Exec(ctx, `DELETE FROM career_checklist WHERE user_id = $1::uuid AND key = $2`, uid, key)
	}
	return err
}

func (s *PGStore) Snapshot(ctx context.Context, uid string, now time.Time) (Snapshot, error) {
	snap := Snapshot{}
	rows, err := s.pool.Query(ctx, `SELECT topic, status, last_practiced_at FROM dsa_items WHERE user_id = $1::uuid`, uid)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var d DSARow
		if err := rows.Scan(&d.Topic, &d.Status, &d.LastPracticedAt); err != nil {
			rows.Close()
			return snap, err
		}
		snap.DSA = append(snap.DSA, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return snap, err
	}
	if snap.Projects, err = s.ListProjects(ctx, uid); err != nil {
		return snap, err
	}
	orows, err := s.pool.Query(ctx, `SELECT o.id::text, o.title, o.organisation, o.kind, o.status, o.deadline, o.applied_at,
	    (SELECT max(e.at) FROM opportunity_events e WHERE e.opportunity_id = o.id AND e.user_id = o.user_id)
	  FROM opportunities o WHERE o.user_id = $1::uuid`, uid)
	if err != nil {
		return snap, err
	}
	for orows.Next() {
		var o OppRow
		if err := orows.Scan(&o.ID, &o.Title, &o.Organisation, &o.Kind, &o.Status, &o.Deadline, &o.AppliedAt, &o.LastEventAt); err != nil {
			orows.Close()
			return snap, err
		}
		snap.Opps = append(snap.Opps, o)
	}
	orows.Close()
	if err := orows.Err(); err != nil {
		return snap, err
	}
	erows, err := s.pool.Query(ctx, `SELECT o.id::text, o.title, o.organisation, e.kind, e.at, coalesce(e.note, '')
	  FROM opportunity_events e JOIN opportunities o ON o.id = e.opportunity_id AND o.user_id = e.user_id
	 WHERE e.user_id = $1::uuid AND e.kind IN ('interview','online_assessment') AND e.at >= $2 ORDER BY e.at LIMIT 50`, uid, now)
	if err != nil {
		return snap, err
	}
	for erows.Next() {
		var e EventRow
		if err := erows.Scan(&e.OpportunityID, &e.Title, &e.Organisation, &e.Kind, &e.At, &e.Note); err != nil {
			erows.Close()
			return snap, err
		}
		snap.Events = append(snap.Events, e)
	}
	erows.Close()
	if err := erows.Err(); err != nil {
		return snap, err
	}
	snap.Checklist, err = s.Checklist(ctx, uid)
	return snap, err
}
