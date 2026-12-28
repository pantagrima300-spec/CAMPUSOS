package auth

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PGStore struct {
	pool       *pgxpool.Pool
	log        *slog.Logger
	reuseGrace time.Duration
}

func NewPGStore(pool *pgxpool.Pool, log *slog.Logger) *PGStore {
	return &PGStore{pool: pool, log: log, reuseGrace: 10 * time.Second}
}

func (s *PGStore) WithReuseGrace(d time.Duration) *PGStore { s.reuseGrace = d; return s }

const uniqueViolation = "23505"

func (s *PGStore) CreateUser(ctx context.Context, email, hash, name string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx,
		`INSERT INTO users (email, password_hash, display_name) VALUES ($1, $2, $3)
		 RETURNING id::text, email::text, display_name`, email, hash, name).Scan(&u.ID, &u.Email, &u.DisplayName)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return User{}, ErrEmailTaken
	}
	return u, err
}

func (s *PGStore) UserByEmail(ctx context.Context, email string) (UserWithHash, error) {
	var u UserWithHash
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, email::text, display_name, password_hash FROM users WHERE email = $1 AND deleted_at IS NULL`, email).
		Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *PGStore) UserByID(ctx context.Context, id string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, email::text, display_name FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, id).
		Scan(&u.ID, &u.Email, &u.DisplayName)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrNotFound
	}
	return u, err
}

func (s *PGStore) CreateRefreshToken(ctx context.Context, t RefreshToken) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at)
		 VALUES ($1::uuid, gen_random_uuid(), $2, $3)`, t.UserID, t.Hash, t.ExpiresAt)
	return err
}

func (s *PGStore) RotateRefreshToken(ctx context.Context, oldHash []byte, next RefreshToken) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		userID, familyID         string
		expired, revoked, recent bool
	)
	err = tx.QueryRow(ctx,
		`SELECT user_id::text, family_id::text, expires_at <= now(), revoked_at IS NOT NULL,
		        COALESCE(revoked_at > now() - make_interval(secs => $2), false)
		   FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE`, oldHash, s.reuseGrace.Seconds()).
		Scan(&userID, &familyID, &expired, &revoked, &recent)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTokenInvalid
	}
	if err != nil {
		return "", err
	}

	if revoked && recent {
		return userID, ErrTokenInvalid
	}
	if revoked {

		if _, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now() WHERE family_id = $1::uuid AND revoked_at IS NULL`, familyID); err != nil {
			return userID, err
		}
		if err := tx.Commit(ctx); err != nil {
			return userID, err
		}
		return userID, ErrTokenReused
	}
	if expired {
		return userID, ErrTokenInvalid
	}

	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1`, oldHash); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at) VALUES ($1::uuid, $2::uuid, $3, $4)`,
		userID, familyID, next.Hash, next.ExpiresAt); err != nil {
		return "", err
	}
	return userID, tx.Commit(ctx)
}

func (s *PGStore) RevokeRefreshToken(ctx context.Context, hash []byte) error {

	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		  WHERE revoked_at IS NULL AND family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash = $1)`, hash)
	return err
}

func (s *PGStore) PasswordHashByID(ctx context.Context, id string) (string, error) {
	var h string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, id).Scan(&h)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return h, err
}

func (s *PGStore) SetPassword(ctx context.Context, id, passwordHash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1::uuid AND deleted_at IS NULL`, id, passwordHash)
	return err
}

func (s *PGStore) RevokeAllRefreshTokens(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1::uuid AND revoked_at IS NULL`, userID)
	return err
}

func (s *PGStore) RecentLoginFailures(ctx context.Context, userID string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE user_id = $1::uuid AND action = 'login_failed' AND created_at >= $2`, userID, since).Scan(&n)
	return n, err
}

func (s *PGStore) Audit(ctx context.Context, userID, action string) {
	var uid any
	if userID != "" {
		uid = userID
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO audit_log (user_id, action) VALUES ($1::uuid, $2)`, uid, action); err != nil {
		s.log.ErrorContext(ctx, "audit write failed", slog.String("action", action), slog.Any("error", err))
	}
}
