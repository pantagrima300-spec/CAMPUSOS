// Package auth implements registration, login and the token lifecycle.
package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

// User is the public identity of a student.
type User struct {
	ID          string
	Email       string
	DisplayName string
}

// UserWithHash is the internal record used for login.
type UserWithHash struct {
	User
	PasswordHash string
}

// RefreshToken is the stored (hashed) form of a refresh token.
type RefreshToken struct {
	UserID    string
	FamilyID  string // empty on first issue; the store assigns one
	Hash      []byte
	ExpiresAt time.Time
}

// Store errors.
var (
	ErrEmailTaken   = errors.New("email already registered")
	ErrNotFound     = errors.New("not found")
	ErrTokenInvalid = errors.New("refresh token invalid or expired")
	ErrTokenReused  = errors.New("refresh token reuse detected")
)

// Store is the persistence port for the auth module.
type Store interface {
	CreateUser(ctx context.Context, email, passwordHash, displayName string) (User, error)
	UserByEmail(ctx context.Context, email string) (UserWithHash, error)
	UserByID(ctx context.Context, id string) (User, error)
	CreateRefreshToken(ctx context.Context, t RefreshToken) error
	// RotateRefreshToken atomically revokes old and stores next in the same
	// family. Presenting an already-revoked token revokes the whole family and
	// returns ErrTokenReused.
	RotateRefreshToken(ctx context.Context, oldHash []byte, next RefreshToken) (userID string, err error)
	RevokeRefreshToken(ctx context.Context, hash []byte) error
	Audit(ctx context.Context, userID, action string)
	// RecentLoginFailures counts audit entries "login_failed" for the user since the given time.
	RecentLoginFailures(ctx context.Context, userID string, since time.Time) (int, error)
}

// Session is the result of a successful authentication.
type Session struct {
	User         User
	AccessToken  string
	ExpiresIn    int // seconds
	RefreshToken string
	RefreshTTL   time.Duration
}

// Service holds auth business logic.
type Service struct {
	store      Store
	tokens     *TokenIssuer
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
	dummyHash  string // verified against when the email is unknown, to equalise timing
	pwned      BreachChecker
	log        *slog.Logger
}

// BreachChecker reports how often a password appears in known breaches.
type BreachChecker interface {
	Count(ctx context.Context, password string) (int, error)
}

// WithBreachCheck turns on refusing breached passwords at registration. Lookup failures never block registration.
func (s *Service) WithBreachCheck(c BreachChecker, log *slog.Logger) *Service {
	s.pwned, s.log = c, log
	return s
}

func NewService(store Store, tokens *TokenIssuer, accessTTL, refreshTTL time.Duration) (*Service, error) {
	dummy, err := HashPassword("campusos-timing-equaliser")
	if err != nil {
		return nil, err
	}
	return &Service{store: store, tokens: tokens, accessTTL: accessTTL, refreshTTL: refreshTTL, now: time.Now, dummyHash: dummy}, nil
}

// Per-account throttle: after maxLoginFailures failed sign-ins inside loginFailureWindow the account refuses all
// sign-ins (even with the right password) until old failures age out. It is temporary on purpose: a permanent
// lockout would let anyone lock a victim out. The per-IP rate limit still applies on top.
const (
	maxLoginFailures   = 10
	loginFailureWindow = 15 * time.Minute
)

var errTooManyAttempts = &httpx.Error{Status: 429, Code: "too_many_attempts", Message: "too many failed sign-in attempts; try again in 15 minutes"}

var errInvalidCredentials = httpx.Unauthorized("invalid email or password")

// NormalizeEmail trims, lowercases and validates an email address.
func NormalizeEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 254 {
		return "", false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
		return "", false
	}
	return s, true
}

// ValidatePassword enforces length only (NIST 800-63B): at least 8 characters (NIST 800-63B's minimum),
// at most 128 (bounds hashing cost). No composition rules.
func ValidatePassword(p string) string {
	n := utf8.RuneCountInString(p)
	switch {
	case n < 8:
		return "must be at least 8 characters"
	case n > 128:
		return "must be at most 128 characters"
	case isCommonPassword(p):
		return "is too common; choose something less guessable"
	}
	return ""
}

func (s *Service) Register(ctx context.Context, email, password, displayName string) (Session, error) {
	fields := map[string]string{}
	e, ok := NormalizeEmail(email)
	if !ok {
		fields["email"] = "enter a valid email address"
	}
	if m := ValidatePassword(password); m != "" {
		fields["password"] = m
	} else if s.pwned != nil && ok { // only for a plausible request, so junk cannot be used to make outbound calls
		if n, err := s.pwned.Count(ctx, password); err != nil {
			if s.log != nil {
				s.log.Warn("breached-password check skipped", "err", err.Error())
			}
		} else if n > 0 {
			fields["password"] = "has appeared in a known data breach; choose a different one"
		}
	}
	displayName = strings.TrimSpace(displayName)
	if n := utf8.RuneCountInString(displayName); n < 1 || n > 80 {
		fields["display_name"] = "must be 1 to 80 characters"
	}
	if len(fields) > 0 {
		return Session{}, httpx.Validation(fields)
	}

	hash, err := HashPassword(password)
	if err != nil {
		return Session{}, err
	}
	u, err := s.store.CreateUser(ctx, e, hash, displayName)
	if errors.Is(err, ErrEmailTaken) {
		return Session{}, httpx.Conflict("email_taken", "an account with this email already exists")
	}
	if err != nil {
		return Session{}, err
	}
	s.store.Audit(ctx, u.ID, "register")
	return s.newSession(ctx, u)
}

func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	e, ok := NormalizeEmail(email)
	if !ok || password == "" || len(password) > 1024 {
		return Session{}, errInvalidCredentials
	}
	u, err := s.store.UserByEmail(ctx, e)
	if errors.Is(err, ErrNotFound) {
		_, _ = VerifyPassword(password, s.dummyHash) // same work as a real check
		return Session{}, errInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	failures, err := s.store.RecentLoginFailures(ctx, u.ID, s.now().Add(-loginFailureWindow))
	if err != nil {
		return Session{}, err
	}
	if failures >= maxLoginFailures {
		s.store.Audit(ctx, u.ID, "login_throttled")
		return Session{}, errTooManyAttempts
	}
	match, err := VerifyPassword(password, u.PasswordHash)
	if err != nil || !match {
		s.store.Audit(ctx, u.ID, "login_failed")
		return Session{}, errInvalidCredentials
	}
	s.store.Audit(ctx, u.ID, "login")
	return s.newSession(ctx, u.User)
}

// Refresh exchanges a refresh token for a new access + refresh token pair.
func (s *Service) Refresh(ctx context.Context, raw string) (Session, error) {
	if raw == "" || len(raw) > 128 {
		return Session{}, httpx.Unauthorized("invalid session")
	}
	next, nextHash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	userID, err := s.store.RotateRefreshToken(ctx, hashToken(raw), RefreshToken{Hash: nextHash, ExpiresAt: s.now().Add(s.refreshTTL)})
	switch {
	case errors.Is(err, ErrTokenReused):
		s.store.Audit(ctx, userID, "refresh_token_reuse")
		return Session{}, httpx.Unauthorized("invalid session")
	case errors.Is(err, ErrTokenInvalid):
		return Session{}, httpx.Unauthorized("invalid session")
	case err != nil:
		return Session{}, err
	}
	u, err := s.store.UserByID(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return Session{}, httpx.Unauthorized("invalid session")
	}
	if err != nil {
		return Session{}, err
	}
	access, err := s.tokens.Issue(u.ID)
	if err != nil {
		return Session{}, err
	}
	return Session{User: u, AccessToken: access, ExpiresIn: int(s.accessTTL.Seconds()), RefreshToken: next, RefreshTTL: s.refreshTTL}, nil
}

// Logout revokes the presented refresh token (idempotent).
func (s *Service) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	return s.store.RevokeRefreshToken(ctx, hashToken(raw))
}

// Authenticate validates an access token and returns the user ID.
func (s *Service) Authenticate(token string) (string, error) { return s.tokens.Verify(token) }

func (s *Service) newSession(ctx context.Context, u User) (Session, error) {
	access, err := s.tokens.Issue(u.ID)
	if err != nil {
		return Session{}, err
	}
	raw, hash, err := newRefreshToken()
	if err != nil {
		return Session{}, err
	}
	if err := s.store.CreateRefreshToken(ctx, RefreshToken{UserID: u.ID, Hash: hash, ExpiresAt: s.now().Add(s.refreshTTL)}); err != nil {
		return Session{}, err
	}
	return Session{User: u, AccessToken: access, ExpiresIn: int(s.accessTTL.Seconds()), RefreshToken: raw, RefreshTTL: s.refreshTTL}, nil
}
