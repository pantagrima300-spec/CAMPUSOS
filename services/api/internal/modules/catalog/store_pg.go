package catalog

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (s *PGStore) SearchUniversities(ctx context.Context, q string, limit int) ([]University, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id::text, name, slug, COALESCE(country, ''), source, verified
		   FROM universities
		  WHERE $1 = '' OR name ILIKE '%' || $1 || '%' ESCAPE '\'
		  ORDER BY verified DESC, name LIMIT $2`, likeEscaper.Replace(q), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []University
	for rows.Next() {
		var u University
		if err := rows.Scan(&u.ID, &u.Name, &u.Slug, &u.Country, &u.Source, &u.Verified); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateUniversity(ctx context.Context, userID, name, slug, country string) (University, bool, error) {
	var u University
	err := s.pool.QueryRow(ctx,
		`INSERT INTO universities (name, slug, country, source, created_by)
		 VALUES ($1, $2, NULLIF($3, ''), 'student', $4::uuid)
		 ON CONFLICT (slug) DO NOTHING
		 RETURNING id::text, name, slug, COALESCE(country, ''), source, verified`, name, slug, country, userID).
		Scan(&u.ID, &u.Name, &u.Slug, &u.Country, &u.Source, &u.Verified)
	if err == nil {
		return u, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return u, false, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT id::text, name, slug, COALESCE(country, ''), source, verified FROM universities WHERE slug = $1`, slug).
		Scan(&u.ID, &u.Name, &u.Slug, &u.Country, &u.Source, &u.Verified)
	return u, false, err
}

func (s *PGStore) ListDepartments(ctx context.Context, universityID string) ([]Department, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id::text, university_id::text, name FROM departments WHERE university_id = $1::uuid ORDER BY name`, universityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Department
	for rows.Next() {
		var d Department
		if err := rows.Scan(&d.ID, &d.UniversityID, &d.Name); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateDepartment(ctx context.Context, userID, universityID, name string) (Department, bool, error) {
	var d Department
	err := s.pool.QueryRow(ctx,
		`INSERT INTO departments (university_id, name, created_by)
		 SELECT u.id, $2, $3::uuid FROM universities u WHERE u.id = $1::uuid
		 ON CONFLICT (university_id, name) DO NOTHING
		 RETURNING id::text, university_id::text, name`, universityID, name, userID).Scan(&d.ID, &d.UniversityID, &d.Name)
	if err == nil {
		return d, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return d, false, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT id::text, university_id::text, name FROM departments WHERE university_id = $1::uuid AND name = $2`, universityID, name).
		Scan(&d.ID, &d.UniversityID, &d.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, false, ErrNotFound // university does not exist
	}
	return d, false, err
}

func (s *PGStore) ListProgrammes(ctx context.Context, departmentID string) ([]Programme, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id::text, university_id::text, department_id::text, name, duration_terms
		   FROM programmes WHERE department_id = $1::uuid ORDER BY name`, departmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Programme
	for rows.Next() {
		var p Programme
		var dur *int32
		if err := rows.Scan(&p.ID, &p.UniversityID, &p.DepartmentID, &p.Name, &dur); err != nil {
			return nil, err
		}
		p.DurationTerms = widen(dur)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateProgramme(ctx context.Context, userID, departmentID, name string, dur *int) (Programme, bool, error) {
	var p Programme
	var got *int32
	err := s.pool.QueryRow(ctx,
		`INSERT INTO programmes (university_id, department_id, name, duration_terms, created_by)
		 SELECT d.university_id, d.id, $2, $3, $4::uuid FROM departments d WHERE d.id = $1::uuid
		 ON CONFLICT (department_id, name) DO NOTHING
		 RETURNING id::text, university_id::text, department_id::text, name, duration_terms`, departmentID, name, dur, userID).
		Scan(&p.ID, &p.UniversityID, &p.DepartmentID, &p.Name, &got)
	if err == nil {
		p.DurationTerms = widen(got)
		return p, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return p, false, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT id::text, university_id::text, department_id::text, name, duration_terms
		   FROM programmes WHERE department_id = $1::uuid AND name = $2`, departmentID, name).
		Scan(&p.ID, &p.UniversityID, &p.DepartmentID, &p.Name, &got)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, ErrNotFound // department does not exist
	}
	p.DurationTerms = widen(got)
	return p, false, err
}

func (s *PGStore) CountCreatedBy(ctx context.Context, userID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM universities WHERE created_by = $1::uuid)
		      + (SELECT count(*) FROM departments  WHERE created_by = $1::uuid)
		      + (SELECT count(*) FROM programmes   WHERE created_by = $1::uuid)`, userID).Scan(&n)
	return n, err
}

func widen(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}
