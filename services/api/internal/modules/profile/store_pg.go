package profile

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// Get loads the profile for userID only; there is no way to address another user.
func (s *PGStore) Get(ctx context.Context, userID string) (Profile, error) {
	var (
		p                      Profile
		uniID, uniName         *string
		deptID, deptName       *string
		progID, progName, year *string
		semester               *int16
	)
	err := s.pool.QueryRow(ctx,
		`SELECT u.id::text, u.email::text, u.display_name,
		        un.id::text, un.name, d.id::text, d.name, pr.id::text, pr.name,
		        w.current_semester, w.academic_year
		   FROM users u
		   LEFT JOIN workspaces w   ON w.user_id = u.id
		   LEFT JOIN universities un ON un.id = w.university_id
		   LEFT JOIN departments d   ON d.id = w.department_id
		   LEFT JOIN programmes pr   ON pr.id = w.programme_id
		  WHERE u.id = $1::uuid AND u.deleted_at IS NULL`, userID).
		Scan(&p.User.ID, &p.User.Email, &p.User.DisplayName,
			&uniID, &uniName, &deptID, &deptName, &progID, &progName, &semester, &year)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	if uniID != nil && semester != nil && year != nil {
		w := &Workspace{University: Ref{ID: *uniID, Name: *uniName}, Semester: int(*semester), AcademicYear: *year}
		if deptID != nil {
			w.Department = &Ref{ID: *deptID, Name: *deptName}
		}
		if progID != nil {
			w.Programme = &Ref{ID: *progID, Name: *progName}
		}
		p.Workspace = w
	}
	return p, nil
}

func (s *PGStore) UpdateDisplayName(ctx context.Context, userID, name string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET display_name = $2 WHERE id = $1::uuid AND deleted_at IS NULL`, userID, name)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// UpsertWorkspace relies on composite foreign keys so a department must belong to
// the university and a programme to the department; violations map to ErrInvalidReference.
func (s *PGStore) UpsertWorkspace(ctx context.Context, userID string, in WorkspaceInput) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO workspaces (user_id, university_id, department_id, programme_id, current_semester, academic_year)
		 VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6)
		 ON CONFLICT (user_id) DO UPDATE SET
		   university_id = EXCLUDED.university_id, department_id = EXCLUDED.department_id,
		   programme_id = EXCLUDED.programme_id, current_semester = EXCLUDED.current_semester,
		   academic_year = EXCLUDED.academic_year`,
		userID, in.UniversityID, in.DepartmentID, in.ProgrammeID, in.Semester, in.AcademicYear)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23514") {
		return ErrInvalidReference
	}
	return err
}
